package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"wk-go/internal/database"
	"wk-go/internal/model"
)

/* ============================================================
 * daka 实习打卡对接
 * 源台：奇营学习 qywk.top（/api/v1/sxdk/* 协议）
 * 配置项（config 表，管理员在系统设置填写）：
 *   daka_qywk_base  源台地址（默认 https://qywk.top）
 *   daka_qywk_user  源台登录账号（user 字段）
 *   daka_qywk_pass  源台登录密码（pass 字段）
 *   daka_del_return 删除订单是否退款（true/false，默认 true）
 * 说明：运行时用账号密码登录源台换取 token 并缓存（过期自动重登），
 *       所有 /sxdk/* 请求都带 Bearer token。源台成功码为 1，
 *       在 dakaPost 出口统一转换为内部约定的 0，保持上层逻辑不变。
 * 旧版 TaiShan 配置（daka_admin/daka_token/daka_ts_version/daka_url_list）
 *   保留兼容但不再使用。
 * ============================================================ */

// ---------- 配置 ----------

func dakaConf(key, def string) string {
	var c model.Config
	if err := database.DB.Where("v = ?", key).First(&c).Error; err == nil && c.K != "" {
		return c.K
	}
	return def
}

func dakaBaseURL() string {
	// 源台地址完全由管理员在后台配置，不提供硬编码默认值
	s := strings.TrimSpace(dakaConf("daka_qywk_base", ""))
	return strings.TrimRight(s, "/")
}

// 源台 token 缓存（进程内），过期后自动重新登录
var (
	dakaTokenMu    sync.Mutex
	dakaTokenCache string
	dakaTokenExp   time.Time
)

// dakaLogin 用配置的账号密码登录源台，返回 token
func dakaLogin() (string, error) {
	base := dakaBaseURL()
	user := dakaConf("daka_qywk_user", "")
	pass := dakaConf("daka_qywk_pass", "")
	if base == "" {
		return "", fmt.Errorf("源台地址未配置，请在后台填写")
	}
	if user == "" || pass == "" {
		return "", fmt.Errorf("源台账号或密码未配置")
	}
	body, _ := json.Marshal(gin.H{"user": user, "pass": pass})
	client := &http.Client{Timeout: 30 * time.Second}
	req, err := http.NewRequest("POST", base+"/api/v1/auth/login", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	var decoded struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if json.Unmarshal(respBody, &decoded) != nil || decoded.Code != 1 || decoded.Data.Token == "" {
		return "", fmt.Errorf("源台登录失败: %s", decoded.Msg)
	}
	return decoded.Data.Token, nil
}

// dakaGetToken 返回可用 token（缓存 30 分钟，失败时强制重登）
func dakaGetToken(force bool) (string, error) {
	dakaTokenMu.Lock()
	defer dakaTokenMu.Unlock()
	if !force && dakaTokenCache != "" && time.Now().Before(dakaTokenExp) {
		return dakaTokenCache, nil
	}
	tok, err := dakaLogin()
	if err != nil {
		return "", err
	}
	dakaTokenCache = tok
	dakaTokenExp = time.Now().Add(30 * time.Minute)
	return tok, nil
}

// 倍率前单价（元/天），各平台单独改
func dakaPlatformPrice(platform string) float64 {
	prices := map[string]float64{
		"zxjy":   0.6, // 职校家园
		"qzt":    0.6, // 黔职通
		"xyb":    0.6, // 校友帮
		"gxy":    0.6, // 工学云
		"xxy":    0.6, // 习讯云
		"xxt":    0.6, // 学习通
		"hzj":    0.6, // 慧职教
		"gxzy":   0.6, // 广西职业
		"jxzhjy": 0.6, // 江西智慧教育
		"cxy":    0.6, // 成学云
		"bx":     0.6, // 博行
	}
	if v, ok := prices[platform]; ok {
		return v
	}
	return 10 // 默认
}

// 前台计价：平台单价 × 当前登录用户 addprice
func dakaQPrice(platform string, addprice float64) float64 {
	return math.Round(addprice*dakaPlatformPrice(platform)*100) / 100
}

// 天数计算：结束日期距今天之间、打卡周期内的天数（移植 PHP timeCalcTrueday）
func dakaCalcDays(now time.Time, endTime, checkWeek string) int {
	if endTime == "" {
		return 0
	}
	// 打卡周期 0-6
	weekStrs := strings.Split(checkWeek, ",")
	weeks := []int{}
	for _, w := range weekStrs {
		if n, err := strconv.Atoi(strings.TrimSpace(w)); err == nil {
			weeks = append(weeks, n)
		}
	}
	sort.Ints(weeks)
	if len(weeks) == 0 {
		weeks = []int{0, 1, 2, 3, 4, 5, 6}
	}

	end, err := time.ParseInLocation("2006-01-02", endTime, time.Local)
	if err != nil {
		return 0
	}
	endSjc := end.Add(24*time.Hour - time.Second) // 结束日 23:59:59
	if endSjc.Before(now) {
		return 0
	}
	nowWeekDay := (int(now.Weekday()) + 6) % 7 // 周一=0 ... 周日=6
	// 本周周末 23:59:59
	weekEndSjc := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, time.Local).Add(time.Duration(6-nowWeekDay) * 24 * time.Hour)

	countLE := func(list []int, day int) int {
		c := 0
		for _, w := range list {
			if w <= day {
				c++
			}
		}
		return c
	}

	nowWeekLast := []int{}
	for _, w := range weeks {
		if w >= nowWeekDay {
			nowWeekLast = append(nowWeekLast, w)
		}
	}
	endWeekDay := (int(endSjc.Weekday()) + 6) % 7

	if !endSjc.After(weekEndSjc) {
		// 结束时间在本周内
		lastWeekLast := 0
		for _, w := range nowWeekLast {
			if w <= endWeekDay {
				lastWeekLast++
			}
		}
		return lastWeekLast
	}
	// 结束时间不在本周内
	endWeekLast := countLE(weeks, endWeekDay)
	intSjc := endSjc.Sub(weekEndSjc.Add(time.Duration(endWeekDay+1) * 24 * time.Hour))
	whole := int(intSjc/(7*24*time.Hour)) * len(weeks)
	return len(nowWeekLast) + whole + endWeekLast
}

// 本站业务日志
func dakaWlog(uid int64, title, msg string, money float64) {
	if uid <= 0 {
		return
	}
	writeLog(uid, "sxdk", title+"："+msg, money, "")
}

// ---------- 源台通信（移植 sendPostRequest）----------

// dakaActionPath 把内部 action 名映射到新源台 /api/v1/sxdk/* 路径
func dakaActionPath(action string) (path string, method string) {
	m := map[string]string{
		"price":           "/sxdk/price",
		"notice":          "/sxdk/notice",
		"order":           "/sxdk/list",
		"addOrder":        "/sxdk/add",
		"editOrder":       "/sxdk/edit",
		"selectOrderById": "/sxdk/list",
		"deleteOrder":     "/sxdk/delete",
		"getLog":          "/sxdk/log",
		"nowCheck":        "/sxdk/now-check",
		"searchPhoneInfo": "/sxdk/search-phone",
		"buPapers":        "/sxdk/papers",
		"papers":          "/sxdk/papers",
		"poi":             "/sxdk/poi",
		"setCheckCode":    "/sxdk/check-code",
		"checkCode":       "/sxdk/check-code",
		"setHolidayCode":  "/sxdk/holiday",
		"holiday":         "/sxdk/holiday",
		"getWxPush":       "/sxdk/wxpush",
		"wxpush":          "/sxdk/wxpush",
		"setWxPush":       "/sxdk/showdoc",
		"bindWx":          "/sxdk/bind-wx",
		"asyncTask":       "/sxdk/async-task",
		"commentList":     "/sxdk/comment/list",
		"commentAdd":      "/sxdk/comment/add",
		"sourceOrder":     "/sxdk/source-order",
		"meta":            "/sxdk/meta",
		"userrow":         "/sxdk/userrow",
	}
	if p, ok := m[action]; ok {
		return p, "POST"
	}
	return "", ""
}

// dakaPost 调用新源台（奇营学习 qywk.top）接口。
// 内部约定：返回 code=0 表示成功（由源台 code=1 转换而来），非 0 表示失败。
// data 为请求体内容：多数接口直接作为 body，add/edit/poi 等需要包一层 {form: ...}。
func dakaPost(urlEnd string, data gin.H, uid int64) gin.H {
	if uid <= 0 {
		return gin.H{"code": 1, "msg": "未登录"}
	}
	path, method := dakaActionPath(urlEnd)
	if path == "" {
		return gin.H{"code": 1, "msg": "未知操作: " + urlEnd}
	}

	// 构造请求体：add/edit/poi/sourceOrder/showdoc/comment 需包一层 form
	wrapped := data
	switch urlEnd {
	case "addOrder", "editOrder", "poi", "sourceOrder", "setWxPush", "commentList", "commentAdd":
		wrapped = gin.H{"form": data}
	}
	body, _ := json.Marshal(wrapped)
	client := &http.Client{Timeout: 120 * time.Second}

	doRequest := func(token string) (gin.H, int, error) {
		url := dakaBaseURL() + "/api/v1" + path
		req, err := http.NewRequest(method, url, bytes.NewReader(body))
		if err != nil {
			return nil, 0, err
		}
		req.Header.Set("Content-Type", "application/json;charset=UTF-8")
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(req)
		if err != nil {
			return nil, 0, err
		}
		defer resp.Body.Close()
		respBody, _ := io.ReadAll(resp.Body)
		status := resp.StatusCode
		var decoded gin.H
		if json.Unmarshal(respBody, &decoded) != nil {
			return nil, status, fmt.Errorf("响应解析失败: %s", string(respBody))
		}
		return decoded, status, nil
	}

	token, err := dakaGetToken(false)
	if err != nil {
		dakaWlog(uid, "源台-登录失败", err.Error(), 0)
		return gin.H{"code": 1, "msg": err.Error()}
	}
	decoded, status, err := doRequest(token)
	// 401/未登录类错误：强制重新登录后重试一次
	if err != nil || status == http.StatusUnauthorized {
		token2, err2 := dakaGetToken(true)
		if err2 == nil {
			if d2, st2, e2 := doRequest(token2); e2 == nil && st2 != http.StatusUnauthorized {
				decoded, status, err = d2, st2, nil
			}
		}
	}
	if err != nil {
		dakaWlog(uid, "源台-网络异常", urlEnd+" "+err.Error(), 0)
		return gin.H{"code": 1, "msg": "网络异常，源台无法连接，请反馈给管理员"}
	}

	// 源台成功码为 1，转换为内部约定的 0
	code := toFloat(decoded["code"])
	if code == 1 {
		converted := gin.H{"code": 0, "msg": decoded["msg"]}
		if v, ok := decoded["data"]; ok {
			converted["data"] = v
		}

		// addOrder 成功：源台 /sxdk/add 不返回新单 id，需回查 /sxdk/list。
		// 注意源台 list 会忽略 phone/platform 等过滤参数、返回当前账号全量订单，
		// 因此这里在本地按 phone+platform 过滤，并取 id 最大的一条作为刚下的单。
		if urlEnd == "addOrder" {
			sel := dakaPost("selectOrderById", gin.H{}, uid)
			matched := []interface{}{}
			if sc := toFloat(sel["code"]); sc == 0 {
				if arr, ok := sel["data"].([]interface{}); ok {
					for _, it := range arr {
						row := dakaAsMap(it)
						if row == nil {
							continue
						}
						if toStr(row["phone"]) == toStr(data["phone"]) && toStr(row["platform"]) == toStr(data["platform"]) {
							matched = append(matched, it)
						}
					}
					sort.SliceStable(matched, func(i, j int) bool {
						return toFloat(dakaAsMap(matched[i])["id"]) > toFloat(dakaAsMap(matched[j])["id"])
					})
				}
			}
			converted["selectOrderById"] = gin.H{"code": 0, "data": matched}
		}
		return converted
	}
	// 失败：透传源台 msg/data，保持 code 非 0
	fail := gin.H{"code": 1, "msg": decoded["msg"]}
	if v, ok := decoded["data"]; ok {
		fail["data"] = v
	}
	return fail
}

func safeURL(url string) string {
	if idx := strings.Index(url, "?"); idx >= 0 {
		return url[:idx]
	}
	return url
}

// wxpush 字段处理
func dakaProcessWxpush(wxpush string) gin.H {
	if wxpush == "" {
		return gin.H{"wxpush": nil}
	}
	var decoded gin.H
	if json.Unmarshal([]byte(wxpush), &decoded) == nil {
		return decoded
	}
	return gin.H{"wxpush": wxpush}
}

// 判断当前用户是否可操作该订单（uid=1 站长可操作所有）
func dakaOwnOrder(uid int64, id int64) (model.SxdkOrder, bool) {
	var o model.SxdkOrder
	q := database.DB.Where("id = ?", id)
	if uid != 1 {
		q = q.Where("uid = ?", uid)
	}
	if err := q.First(&o).Error; err != nil {
		return o, false
	}
	return o, true
}

// ---------- 入口 ----------

// DakaAPI 实习打卡统一入口 GET /api/daka/api
func DakaAPI(c *gin.Context) {
	uidAny, _ := c.Get("uid")
	uid, _ := uidAny.(int64)
	if uid <= 0 {
		c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "未登录"})
		return
	}
	var user model.User
	if err := database.DB.First(&user, uid).Error; err != nil {
		c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "用户不存在"})
		return
	}
	act := c.Query("act")
	if act == "" {
		act = c.PostForm("act")
	}
	form := gin.H{}
	// 支持 form 与 JSON body
	if c.Request.Method == http.MethodPost {
		ct := c.GetHeader("Content-Type")
		if strings.Contains(ct, "application/json") {
			var body gin.H
			if err := c.ShouldBindJSON(&body); err == nil {
				form = body
			}
		} else {
			c.Request.ParseForm()
			for k, v := range c.Request.PostForm {
				form[k] = v[0]
			}
		}
	} else {
		for k, v := range c.Request.URL.Query() {
			form[k] = v[0]
		}
	}
	dakaHandle(c, act, form, user)
}

// dakaAsMap 兼容 gin.H 与 encoding/json 解出的 map[string]interface{}
func dakaAsMap(v interface{}) map[string]interface{} {
	switch m := v.(type) {
	case gin.H:
		return map[string]interface{}(m)
	case map[string]interface{}:
		return m
	default:
		return nil
	}
}

// dakaOrderList 可复用的打卡订单列表逻辑（供内部 DakaAPI 与对外 partner API 共用）
func dakaOrderList(form gin.H, user model.User) gin.H {
	uid := user.UID
	s := func(k string) string { return strings.TrimSpace(toStr(form[k])) }

	var list []model.SxdkOrder
	q := database.DB.Where("uid = ?", uid)
	if s("id") != "" {
		q = q.Where("id = ?", parseInt64(s("id")))
	}
	if s("platform") != "" {
		q = q.Where("platform = ?", s("platform"))
	}
	q.Order("id desc").Find(&list)
	type row struct {
		model.SxdkOrder
		Price   float64 `json:"price"`
		Day     int     `json:"day"`
		Expired bool    `json:"expired"`
	}
	out := []row{}
	for _, o := range list {
		day := dakaCalcDays(time.Now(), o.EndTime, o.CheckWeek)
		expired := false
		if et, err := time.ParseInLocation("2006-01-02", o.EndTime, time.Local); err == nil {
			expired = et.Add(24*time.Hour - time.Second).Before(time.Now())
		}
		out = append(out, row{SxdkOrder: o, Price: dakaQPrice(o.Platform, user.AddPrice), Day: day, Expired: expired})
	}
	return gin.H{"code": 0, "data": out}
}

// dakaAddOrder 可复用的打卡下单逻辑（供内部 DakaAPI 与对外 partner API 共用）
// 返回值沿用内部协议：code=0 成功，非 0 失败；成功时额外带 data 方便对外接口取订单号
func dakaAddOrder(form gin.H, user model.User) gin.H {
	uid := user.UID
	formD := gin.H{}
	if f, ok := form["form"].(map[string]interface{}); ok {
		formD = f
	} else if f, ok := form["form"].(gin.H); ok {
		formD = f
	} else if f, ok := form["form"].(string); ok {
		json.Unmarshal([]byte(f), &formD)
	}
	if len(formD) == 0 {
		formD = form
	}
	platform := toStr(formD["platform"])
	phone := toStr(formD["phone"])
	password := toStr(formD["password"])
	name := toStr(formD["name"])
	gwName := toStr(formD["gwName"])
	address := toStr(formD["address"])
	lng := toStr(formD["lng"])
	lat := toStr(formD["lat"])
	checkTime := toStr(formD["check_time"])
	upCheckTime := toStr(formD["up_check_time"])
	downCheckTime := toStr(formD["down_check_time"])
	checkWeek := toStr(formD["check_week"])
	endTime := toStr(formD["end_time"])
	dayPaper := toInt(formD["day_paper"])
	weekPaper := toInt(formD["week_paper"])
	monthPaper := toInt(formD["month_paper"])
	runType := toInt(formD["runType"])
	// 新源台下单必填的地区信息（由“获取信息”回填）
	addressOld := toStr(formD["addressOld"])
	country := toStr(formD["country"])
	province := toStr(formD["province"])
	city := toStr(formD["city"])
	adcode := toStr(formD["adcode"])
	// 报告配置：周报提交周(1-7)、月报提交日、字数限制 JSON
	weekPaperSubmitWeek := toInt(formD["weekPaperSubmitWeek"])
	if weekPaperSubmitWeek == 0 {
		weekPaperSubmitWeek = 7
	}
	monthPaperSubmitMonth := toInt(formD["monthPaperSubmitMonth"])
	// 遵循法定节假日：源台 1=遵循 2=不遵循，默认不遵循
	holiday := toInt(formD["holiday"])
	if holiday != 1 {
		holiday = 2
	}
	paperNumSetting := toStr(formD["paperNumSetting"])
	if strings.TrimSpace(paperNumSetting) == "" {
		paperNumSetting = `{"day":{"minSize":0,"maxSize":0},"week":{"minSize":0,"maxSize":0},"month":{"minSize":0,"maxSize":0},"summary":{"minSize":0,"maxSize":0}}`
	}

	// 新源台必填校验要求经纬度；缺失时给出明确提示
	if strings.TrimSpace(lng) == "" || strings.TrimSpace(lat) == "" {
		return gin.H{"code": 1, "msg": "请先获取信息以补全经纬度"}
	}
	// 地区信息也是源台必填，缺失时引导用户重新获取信息
	if strings.TrimSpace(addressOld) == "" || strings.TrimSpace(country) == "" || strings.TrimSpace(province) == "" || strings.TrimSpace(city) == "" || strings.TrimSpace(adcode) == "" {
		return gin.H{"code": 1, "msg": "请先点击\"获取信息\"补全地区信息"}
	}
	// 当前前端开关用 0/1，新源台日报/周报/月报约定为 1=开启 2=关闭，这里做归一化
	paperFlag := func(v int) int {
		if v > 0 {
			return 1
		}
		return 2
	}

	day := dakaCalcDays(time.Now(), endTime, checkWeek)
	bei := 1
	if platform == "xyb" && runType == 3 {
		bei = 5
	}
	var cnt int64
	database.DB.Model(&model.SxdkOrder{}).Where("uid = ? AND phone = ? AND platform = ?", uid, phone, platform).Count(&cnt)
	if cnt > 0 {
		return gin.H{"code": 1, "msg": "订单已存在"}
	}
	et, err := time.ParseInLocation("2006-01-02", endTime, time.Local)
	if err != nil || !et.Add(24*time.Hour-time.Second).After(time.Now()) {
		return gin.H{"code": 1, "msg": "下单天数不符合规范"}
	}
	money := dakaQPrice(platform, user.AddPrice) * float64(day) * float64(bei)
	if money < 0 {
		return gin.H{"code": 1, "msg": "金额异常"}
	}
	if user.Money < math.Round(money) {
		return gin.H{"code": 1, "msg": "余额不足"}
	}
	res := dakaPost("addOrder", gin.H{
		"platform": platform, "phone": phone, "password": password, "name": name,
		"gwName": gwName, "address": address, "addressOld": addressOld,
		"country": country, "province": province, "city": city, "adcode": adcode,
		"lng": lng, "lat": lat,
		"check_time": checkTime, "up_check_time": upCheckTime,
		"down_check_time": downCheckTime, "check_week": checkWeek, "end_time": endTime,
		"day_paper": paperFlag(dayPaper), "week_paper": paperFlag(weekPaper), "month_paper": paperFlag(monthPaper),
		"weekPaperSubmitWeek": weekPaperSubmitWeek - 1, "monthPaperSubmitMonth": monthPaperSubmitMonth,
		"holiday": holiday, "randomLocation": 2, "paperNumSetting": paperNumSetting,
		"runType": runType,
	}, uid)
	if code := toFloat(res["code"]); code != 0 {
		return res
	}
	sel := dakaAsMap(res["selectOrderById"])
	var upID int64
	if arr, ok := sel["data"].([]interface{}); ok && len(arr) >= 1 {
		// 回查结果已按 id 倒序，取首条即刚下的单
		if row0 := dakaAsMap(arr[0]); row0 != nil {
			upID = int64(toFloat(row0["id"]))
		}
	}
	if upID <= 0 {
		return gin.H{"code": 1, "msg": "下单失败，源台未返回订单编号，请联系管理员"}
	}
	if upCheckTime == "" {
		upCheckTime = checkTime
	}
	wxpush := map[string]interface{}{"wxpush": ""}
	if platform == "xyb" {
		wxpush["runType"] = runType
	}
	wxpushJSON, _ := json.Marshal(wxpush)
	now := time.Now()
	nw := model.SxdkOrder{
		SxdkID: upID, UID: uid, Platform: platform, Phone: phone, Password: password,
		Code: 1, WxPush: string(wxpushJSON), Name: name, GwName: gwName, Address: address,
		AddressOld: addressOld, Country: country, Province: province, City: city, Adcode: adcode,
		Lng: lng, Lat: lat, UpCheckTime: upCheckTime, DownCheck: downCheckTime, CheckWeek: checkWeek,
		EndTime: endTime, DayPaper: dayPaper, WeekPaper: weekPaper, MonthPaper: monthPaper, RunType: runType,
		WeekPaperSubmitWeek: weekPaperSubmitWeek, MonthPaperSubmitMonth: monthPaperSubmitMonth, PaperNumSetting: paperNumSetting,
		Holiday:    holiday,
		CreateTime: now.Format("2006-01-02 15:04:05"), UpdateTime: now.Format("2006-01-02 15:04:05"),
	}
	if err := database.DB.Create(&nw).Error; err != nil {
		return gin.H{"code": 1, "msg": "本地记录失败"}
	}
	database.DB.Model(&user).Update("money", user.Money-money)
	dakaWlog(uid, "TaiShan-本台添加成功", fmt.Sprintf("%s %s 对接id：%d 天数：%d 结束：%s 扣除%.2f", platform, phone, upID, day, endTime, money), -money)
	return gin.H{
		"code": 0,
		"msg":  fmt.Sprintf("订单添加成功，扣除%.2f元！", money),
		"data": gin.H{"id": nw.ID, "sxdkId": upID, "platform": platform, "day": day, "money": round2(money)},
	}
}

// dakaDeleteOrder 可复用的打卡删单/退款逻辑（供内部 DakaAPI 与对外 partner API 共用）
func dakaDeleteOrder(form gin.H, user model.User) gin.H {
	uid := user.UID
	s := func(k string) string { return strings.TrimSpace(toStr(form[k])) }
	id := parseInt64(s("id"))
	o, ok := dakaOwnOrder(uid, id)
	if !ok {
		return gin.H{"code": 1, "msg": "您无此订单"}
	}
	res := dakaPost("deleteOrder", gin.H{"id": o.SxdkID, "platform": o.Platform, "check_week": o.CheckWeek, "end_time": o.EndTime, "wxpush": o.WxPush}, uid)
	if code := toFloat(res["code"]); code != 0 {
		msg, _ := res["msg"].(string)
		dakaWlog(uid, "TaiShan-删单失败", fmt.Sprintf("本台id：%d 原因：%s", id, msg), 0)
		return gin.H{"code": 1, "msg": "删除失败，请联系管理员"}
	}
	otherMsg := ""
	refund := 0.0
	day := dakaCalcDays(time.Now(), o.EndTime, o.CheckWeek)
	if dakaConf("daka_del_return", "true") == "true" {
		wx := dakaProcessWxpush(o.WxPush)
		bei := 1
		if o.Platform == "xyb" {
			if rt, ok := wx["runType"].(float64); ok && rt == 3 {
				bei = 5
			}
		}
		refund = dakaQPrice(o.Platform, user.AddPrice) * float64(day) * float64(bei)
		if refund > 0 {
			if et, err := time.ParseInLocation("2006-01-02", o.EndTime, time.Local); err == nil && et.Add(24*time.Hour-time.Second).After(time.Now()) {
				otherMsg = fmt.Sprintf("，订单未到期，已退款：%.2f", refund)
				database.DB.Model(&user).Update("money", user.Money+refund)
			} else {
				otherMsg = "，此订单已到期，无需退款"
				refund = 0
			}
		}
	}
	database.DB.Delete(&o)
	dakaWlog(uid, "TaiShan-删单成功", fmt.Sprintf("本台id：%d 对接id：%d %s 结束：%s 剩余天数：%d%s", id, o.SxdkID, o.Platform, o.EndTime, day, otherMsg), refund)
	return gin.H{"code": 0, "msg": "删除成功" + otherMsg, "data": gin.H{"id": id, "refund": round2(refund)}}
}

func dakaHandle(c *gin.Context, act string, form gin.H, user model.User) {
	uid := user.UID
	s := func(k string) string { return strings.TrimSpace(toStr(form[k])) }

	switch act {
	case "price":
		// 各平台今日单价
		platforms := []string{"zxjy", "qzt", "xyb", "gxy", "xxy", "xxt", "hzj", "gxzy", "jxzhjy", "cxy", "bx"}
		names := map[string]string{"zxjy": "职校家园", "qzt": "黔职通", "xyb": "校友帮", "gxy": "工学云", "xxy": "习讯云", "xxt": "学习通", "hzj": "慧职教", "gxzy": "广西职业", "jxzhjy": "江西智慧教育", "cxy": "成学云", "bx": "博行"}
		data := gin.H{}
		for _, p := range platforms {
			data[p] = gin.H{"name": names[p], "price": dakaQPrice(p, user.AddPrice), "yuan": dakaPlatformPrice(p)}
		}
		c.JSON(http.StatusOK, gin.H{"code": 0, "data": data})
	case "getNotice":
		c.JSON(http.StatusOK, gin.H{"code": 0, "data": dakaConf("tcgonggao", "")})
	case "order":
		// 我的订单列表 + 平台价格/剩余天数
		c.JSON(http.StatusOK, dakaOrderList(form, user))
	case "add":
		c.JSON(http.StatusOK, dakaAddOrder(form, user))
	case "searchPhoneInfo":
		// 源台 search-phone 接收整个表单；runType 决定运行方式：
		//   1=抓包（需先远程抓包）2=账密1号（无需抓包）3=绑微1号（需先绑定微信）。
		// 必须透传 runType，否则源台按默认抓包处理，报"未进行远程抓包，请先抓包"。
		sp := gin.H{}
		for k, v := range form {
			sp[k] = v
		}
		sp["platform"] = s("platform")
		sp["phone"] = s("phone")
		sp["password"] = s("password")
		rt := toInt(form["runType"])
		if rt == 0 {
			rt = 2 // 默认账密1号（无需抓包）
		}
		sp["runType"] = rt
		res := dakaPost("searchPhoneInfo", sp, uid)
		c.JSON(http.StatusOK, res)
	case "del":
		c.JSON(http.StatusOK, dakaDeleteOrder(form, user))
	case "getLog":
		id := parseInt64(s("id"))
		o, ok := dakaOwnOrder(uid, id)
		if !ok {
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "您无此订单"})
			return
		}
		c.JSON(http.StatusOK, dakaPost("getLog", gin.H{"id": o.SxdkID}, uid))
	case "nowCheck":
		id := parseInt64(s("id"))
		platform := s("platform")
		money := dakaQPrice(platform, user.AddPrice)
		if user.Money < math.Round(money) {
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "余额不足"})
			return
		}
		o, ok := dakaOwnOrder(uid, id)
		if !ok {
			if uid == 1 {
				c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "立即打卡涉及扣费，站长无法操作代理订单"})
				return
			}
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "您无此订单"})
			return
		}
		res := dakaPost("nowCheck", gin.H{"id": o.SxdkID, "platform": o.Platform}, uid)
		if code := toFloat(res["code"]); code == 0 {
			database.DB.Model(&user).Update("money", user.Money-money)
			dakaWlog(uid, "TaiShan-立即打卡成功", fmt.Sprintf("本台id：%d 平台：%s 对接id：%d 扣除%.2f", id, platform, o.SxdkID, money), -money)
		} else {
			msg, _ := res["msg"].(string)
			dakaWlog(uid, "TaiShan-立即打卡失败", fmt.Sprintf("本台id：%d 原因：%s", id, msg), 0)
		}
		c.JSON(http.StatusOK, res)
	case "buPapers":
		id := parseInt64(s("id"))
		startTime := s("startTime")
		endTime := s("endTime")
		levelName := s("levelName")
		o, ok := dakaOwnOrder(uid, id)
		if !ok {
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "您无此订单"})
			return
		}
		res := dakaPost("buPapers", gin.H{"id": o.SxdkID, "phone": o.Phone, "platform": o.Platform, "startTime": startTime, "endTime": endTime, "levelName": levelName}, uid)
		if code := toFloat(res["code"]); code == 0 {
			dakaWlog(uid, "TaiShan-补报告成功", fmt.Sprintf("本台id：%d 类型：%s 区间：%s-%s", id, levelName, startTime, endTime), 0)
		} else {
			msg, _ := res["msg"].(string)
			dakaWlog(uid, "TaiShan-补报告失败", fmt.Sprintf("本台id：%d 类型：%s 原因：%s", id, levelName, msg), 0)
		}
		c.JSON(http.StatusOK, res)
	case "changeCheckCode":
		id := parseInt64(s("id"))
		code := toInt(form["code"])
		o, ok := dakaOwnOrder(uid, id)
		if !ok {
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "您无此订单"})
			return
		}
		res := dakaPost("setCheckCode", gin.H{"id": o.SxdkID, "platform": o.Platform, "code": code}, uid)
		if codef := toFloat(res["code"]); codef == 0 {
			database.DB.Model(&o).Update("code", code)
			dakaWlog(uid, "TaiShan-改状态成功", fmt.Sprintf("本台id：%d code：%d", id, code), 0)
		} else {
			msg, _ := res["msg"].(string)
			dakaWlog(uid, "TaiShan-改状态失败", fmt.Sprintf("本台id：%d 原因：%s", id, msg), 0)
		}
		c.JSON(http.StatusOK, res)
	case "changeHolidayCode":
		id := parseInt64(s("id"))
		code := toInt(form["code"])
		o, ok := dakaOwnOrder(uid, id)
		if !ok {
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "您无此订单"})
			return
		}
		res := dakaPost("setHolidayCode", gin.H{"id": o.SxdkID, "platform": o.Platform, "code": code}, uid)
		if codef := toFloat(res["code"]); codef == 0 {
			dakaWlog(uid, "TaiShan-改节假日成功", fmt.Sprintf("本台id：%d code：%d", id, code), 0)
		} else {
			msg, _ := res["msg"].(string)
			dakaWlog(uid, "TaiShan-改节假日失败", fmt.Sprintf("本台id：%d 原因：%s", id, msg), 0)
		}
		c.JSON(http.StatusOK, res)
	case "getWxPush":
		id := parseInt64(s("id"))
		o, ok := dakaOwnOrder(uid, id)
		if !ok {
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "您无此订单"})
			return
		}
		c.JSON(http.StatusOK, dakaPost("getWxPush", gin.H{"id": o.SxdkID}, uid))
	case "setWxPush":
		// 保存微信推送地址（源台 /sxdk/showdoc，form 包装由 dakaPost 处理）
		id := parseInt64(s("id"))
		wxpush := strings.TrimSpace(s("wxpush"))
		o, ok := dakaOwnOrder(uid, id)
		if !ok {
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "您无此订单"})
			return
		}
		res := dakaPost("setWxPush", gin.H{"id": o.SxdkID, "wxpush": wxpush}, uid)
		if code := toFloat(res["code"]); code == 0 {
			wx := dakaProcessWxpush(o.WxPush)
			wx["wxpush"] = wxpush
			if wxJSON, err := json.Marshal(wx); err == nil {
				database.DB.Model(&o).Update("wxpush", string(wxJSON))
			}
		}
		c.JSON(http.StatusOK, res)
	case "bindWx":
		// 升级绑微（仅校友帮账密方式可用）：源台 /sxdk/bind-wx {id}
		id := parseInt64(s("id"))
		o, ok := dakaOwnOrder(uid, id)
		if !ok {
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "您无此订单"})
			return
		}
		if o.Platform != "xyb" || o.RunType != 2 {
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "仅校友帮账密方式订单可升级绑微"})
			return
		}
		res := dakaPost("bindWx", gin.H{"id": o.SxdkID}, uid)
		if code := toFloat(res["code"]); code != 0 {
			msg, _ := res["msg"].(string)
			dakaWlog(uid, "源台-升级绑微失败", fmt.Sprintf("本台id：%d 原因：%s", id, msg), 0)
		} else {
			// 升级绑微成功：同步本地为绑微1号(runType=3)，后续改单按 5 倍单价计费
			updates := map[string]interface{}{"runType": 3}
			wx := dakaProcessWxpush(o.WxPush)
			wx["runType"] = 3
			if wxJSON, err := json.Marshal(wx); err == nil {
				updates["wxpush"] = string(wxJSON)
			}
			database.DB.Model(&o).Updates(updates)
		}
		c.JSON(http.StatusOK, res)
	case "asyncTask":
		// 补卡/报告记录：源台 /sxdk/async-task {id}
		id := parseInt64(s("id"))
		o, ok := dakaOwnOrder(uid, id)
		if !ok {
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "您无此订单"})
			return
		}
		c.JSON(http.StatusOK, dakaPost("asyncTask", gin.H{"id": o.SxdkID}, uid))
	case "commentList":
		// 问题反馈列表：源台 /sxdk/comment/list {form:{id}}
		id := parseInt64(s("id"))
		o, ok := dakaOwnOrder(uid, id)
		if !ok {
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "您无此订单"})
			return
		}
		c.JSON(http.StatusOK, dakaPost("commentList", gin.H{"id": o.SxdkID}, uid))
	case "commentAdd":
		// 提交问题反馈：源台 /sxdk/comment/add {form:{id,phone,platform,question}}
		id := parseInt64(s("id"))
		question := strings.TrimSpace(s("question"))
		if question == "" {
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "请填写反馈内容"})
			return
		}
		o, ok := dakaOwnOrder(uid, id)
		if !ok {
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "您无此订单"})
			return
		}
		res := dakaPost("commentAdd", gin.H{
			"id": o.SxdkID, "phone": o.Phone, "platform": o.Platform, "question": question,
		}, uid)
		c.JSON(http.StatusOK, res)
	case "querySourceOrder":
		id := parseInt64(s("id"))
		o, ok := dakaOwnOrder(uid, id)
		if !ok {
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "您无此订单"})
			return
		}
		res := dakaPost("sourceOrder", gin.H{"id": o.SxdkID}, uid)
		if code := toFloat(res["code"]); code != 0 {
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "订单不存在，请联系管理员"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"code": 0, "data": res["data"]})
	case "edit":
		formD := gin.H{}
		if f, ok := form["form"].(map[string]interface{}); ok {
			formD = f
		} else if f, ok := form["form"].(string); ok {
			json.Unmarshal([]byte(f), &formD)
		}
		if len(formD) == 0 {
			formD = form
		}
		id := parseInt64(toStr(formD["id"]))
		platform := toStr(formD["platform"])
		phone := toStr(formD["phone"])
		password := toStr(formD["password"])
		name := toStr(formD["name"])
		address := toStr(formD["address"])
		checkTime := toStr(formD["check_time"])
		upCheckTime := toStr(formD["up_check_time"])
		downCheckTime := toStr(formD["down_check_time"])
		checkWeek := toStr(formD["check_week"])
		endTime := toStr(formD["end_time"])
		dayPaper := toInt(formD["day_paper"])
		weekPaper := toInt(formD["week_paper"])
		monthPaper := toInt(formD["month_paper"])
		runType := toInt(formD["runType"])

		var o model.SxdkOrder
		if err := database.DB.Where("id = ? AND uid = ? AND phone = ?", id, uid, phone).First(&o).Error; err != nil {
			if uid == 1 {
				c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "改单涉及扣费，站长无法操作代理订单"})
				return
			}
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "您无此订单"})
			return
		}
		oldEnd, _ := time.ParseInLocation("2006-01-02", o.EndTime, time.Local)
		newEnd, _ := time.ParseInLocation("2006-01-02", endTime, time.Local)
		now := time.Now()
		var day int
		if !oldEnd.Add(24*time.Hour-time.Second).After(now) && newEnd.Add(24*time.Hour-time.Second).After(now) {
			day = dakaCalcDays(now, endTime, checkWeek)
		} else {
			if !newEnd.Add(24*time.Hour-time.Second).After(oldEnd.Add(24*time.Hour-time.Second)) && o.CheckWeek == checkWeek {
				day = 0
			} else {
				oldDay := dakaCalcDays(now, o.EndTime, o.CheckWeek)
				newDay := dakaCalcDays(now, endTime, checkWeek)
				day = newDay - oldDay
				if day < 0 {
					day = 0
				}
			}
		}
		bei := 1
		if platform == "xyb" && runType == 3 {
			bei = 5
		}
		money := dakaQPrice(platform, user.AddPrice) * float64(day) * float64(bei)
		if user.Money < math.Round(money) {
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "余额不足"})
			return
		}
		formD["id"] = o.SxdkID
		// 报告开关 0/1 -> 新源台 1=开启 2=关闭
		pf := func(v interface{}) int {
			if toInt(v) > 0 {
				return 1
			}
			return 2
		}
		formD["day_paper"] = pf(formD["day_paper"])
		formD["week_paper"] = pf(formD["week_paper"])
		formD["month_paper"] = pf(formD["month_paper"])
		// 周报提交周：前端 1-7 -> 源台 0-6
		ws := toInt(formD["weekPaperSubmitWeek"])
		if ws == 0 {
			ws = 7
		}
		formD["weekPaperSubmitWeek"] = ws - 1
		// 源台改单同样要求地区与报告配置字段，缺失时用本地订单已有值兜底
		for k, fallback := range map[string]string{
			"addressOld": o.AddressOld, "country": o.Country, "province": o.Province,
			"city": o.City, "adcode": o.Adcode, "paperNumSetting": o.PaperNumSetting,
		} {
			if strings.TrimSpace(toStr(formD[k])) == "" && fallback != "" {
				formD[k] = fallback
			}
		}
		// holiday 规范化：前端未传时用本地值，最终只保留 1/2
		eh := toInt(formD["holiday"])
		if eh == 0 {
			eh = o.Holiday
		}
		if eh != 1 {
			eh = 2
		}
		formD["holiday"] = eh
		if strings.TrimSpace(toStr(formD["paperNumSetting"])) == "" {
			formD["paperNumSetting"] = `{"day":{"minSize":0,"maxSize":0},"week":{"minSize":0,"maxSize":0},"month":{"minSize":0,"maxSize":0},"summary":{"minSize":0,"maxSize":0}}`
		}
		res := dakaPost("editOrder", formD, uid)
		if code := toFloat(res["code"]); code != 0 {
			msg, _ := res["msg"].(string)
			dakaWlog(uid, "TaiShan-改单失败", fmt.Sprintf("本台id：%d 对接id：%d 原因：%s", id, o.SxdkID, msg), 0)
			c.JSON(http.StatusOK, res)
			return
		}
		if upCheckTime == "" {
			upCheckTime = checkTime
		}
		wx := dakaProcessWxpush(o.WxPush)
		if platform == "xyb" {
			wx["runType"] = runType
		}
		wxJSON, _ := json.Marshal(wx)
		nowStrV := now.Format("2006-01-02 15:04:05")
		database.DB.Model(&o).Updates(map[string]interface{}{
			"password": password, "name": name, "address": address,
			"addressOld": toStr(formD["addressOld"]), "country": toStr(formD["country"]),
			"province": toStr(formD["province"]), "city": toStr(formD["city"]), "adcode": toStr(formD["adcode"]),
			"up_check_time": upCheckTime, "down_check_time": downCheckTime,
			"check_week": checkWeek, "end_time": endTime, "wxpush": string(wxJSON),
			"day_paper": dayPaper, "week_paper": weekPaper, "month_paper": monthPaper,
			"weekPaperSubmitWeek": ws, "monthPaperSubmitMonth": toInt(formD["monthPaperSubmitMonth"]),
			"paperNumSetting": toStr(formD["paperNumSetting"]), "holiday": eh,
			"updateTime": nowStrV,
		})
		database.DB.Model(&user).Update("money", user.Money-money)
		dakaWlog(uid, "TaiShan-改单成功", fmt.Sprintf("%s %s 本台id：%d 对接id：%d 增加天数：%d 原结束：%s 现结束：%s 扣除%.2f", platform, phone, id, o.SxdkID, day, o.EndTime, endTime, money), -money)
		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": fmt.Sprintf("订单修改成功,扣费：%.2f", money), "msgs": res["msg"]})
	case "xxtGetSchoolList":
		c.JSON(http.StatusOK, dakaPost("xxtGetSchoolList", gin.H{"filter": s("filter")}, uid))
	case "hzjGetSchoolList":
		client := &http.Client{Timeout: 10 * time.Second}
		req, _ := http.NewRequest("POST", "https://hzj.gzdekan.com/api/getSchoolListWeb?authorization=", nil)
		req.Header.Set("User-Agent", "MyCustomUserAgent/1.0")
		resp, err := client.Do(req)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "获取失败"})
			return
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		c.Data(http.StatusOK, "application/json; charset=utf-8", body)
	case "xxyGetSchoolList":
		// 官方接口 + 源台回退
		c.JSON(http.StatusOK, dakaPost("xxyGetSchoolList", gin.H{}, uid))
	case "get_userrow":
		if uid == 1 {
			res := dakaPost("get_userrow", gin.H{}, uid)
			if code := toFloat(res["code"]); code == 0 {
				c.JSON(http.StatusOK, gin.H{"code": 0, "data": res["data"]})
				return
			}
			c.JSON(http.StatusOK, gin.H{"code": 1, "data": gin.H{"msg": ""}})
			return
		}
		c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "权限不足"})
	case "yunOrder":
		if uid == 1 {
			res := dakaPost("yunOrder", gin.H{}, uid)
			if code := toFloat(res["code"]); code == 0 {
				fixNum := 0
				if arr, ok := res["data"].([]interface{}); ok {
					for _, it := range arr {
						row, _ := it.(map[string]interface{})
						upID := int64(toFloat(row["id"]))
						platform := toStr(row["platform"])
						code := int(toFloat(row["code"]))
						wxpush := toStr(row["wxpush"])
						endTime := toStr(row["end_time"])
						phone := toStr(row["phone"])
						password := toStr(row["password"])
						var exist model.SxdkOrder
						if database.DB.Where("sxdkId = ? AND platform = ?", upID, platform).First(&exist).Error == nil {
							database.DB.Model(&exist).Updates(map[string]interface{}{"code": code, "wxpush": wxpush, "end_time": endTime})
						}
						// 修补缺失 sxdkId 订单
						var miss model.SxdkOrder
						if database.DB.Where("phone = ? AND password = ? AND platform = ? AND sxdkId = 0", phone, password, platform).First(&miss).Error == nil {
							database.DB.Model(&miss).Updates(map[string]interface{}{"sxdkId": upID, "code": code, "wxpush": wxpush, "end_time": endTime})
							fixNum++
						}
					}
					countNum := len(arr)
					c.JSON(http.StatusOK, gin.H{"code": 0, "msg": fmt.Sprintf("拉取完成！同步：'%d'条成功，修复订单：'%d'条", countNum, fixNum), "data": res["data"]})
					return
				}
				c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "拉取完成！", "data": res["data"]})
				return
			}
			msg, _ := res["msg"].(string)
			c.JSON(http.StatusOK, gin.H{"code": 1, "msg": fmt.Sprintf("拉取失败：'%s'", msg)})
			return
		}
		c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "权限不足"})
	default:
		c.JSON(http.StatusOK, gin.H{"code": 1, "msg": "未知操作"})
	}
}

// ---------- 辅助 ----------

func toStr(v interface{}) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case int:
		return strconv.Itoa(t)
	case nil:
		return ""
	default:
		return fmt.Sprintf("%v", t)
	}
}

func toFloat(v interface{}) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case string:
		f, _ := strconv.ParseFloat(t, 64)
		return f
	case int:
		return float64(t)
	default:
		return 0
	}
}

func toInt(v interface{}) int {
	return int(toFloat(v))
}

func atoiSafeInt(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
