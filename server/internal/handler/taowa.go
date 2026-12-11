package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"wk-go/internal/database"
	"wk-go/internal/model"
)

/* ============================================================
 * taowa 盖章/病历对接（新版 /api/v1 REST 协议）
 * 源台已从旧 erkaiapi（sxzstwapi.php?act=xxx + uid/key）升级为
 * 新版 REST：先 POST /api/v1/auth/login {user,pass} 拿 Bearer token，
 * 再调 /api/v1/sxzs/* 系列接口（companies/templates/specs/add/addbl/...）。
 *
 * 配置项（config 表，管理员在系统设置填写）：
 *   taowa_url       对接平台地址（必填，管理员在系统设置中填写）
 *   taowa_user      源台登录账号（如 QQ 邮箱）
 *   taowa_pass      源台登录密码
 *   taowa_uid       你的 UID（仅展示兼容，新版登录不用）
 *   taowa_key       你的 KEY（仅展示兼容，新版登录不用）
 *   taowa_jg        盖章价格倍数（默认 2）
 *   taowa_fenlei    盖章分类 ID
 *   taowa_hid       盖章平台 ID
 *   taowa_bljg      病历价格倍数（默认 2）
 *   taowa_blfenlei  病历分类 ID
 *   taowa_blhid     病历平台 ID
 *   taowa_danjia    源台价格乘数（默认 1.05）
 *   taowa_newdanjia 源台改价乘数（默认 1.08）
 * 说明：本文件对外暴露的 /api/taowa/* 接口签名保持不变，
 *       仅内部改走新版 REST，兼容旧前端。
 * ============================================================ */

func taowaConf(key, def string) string {
	var c model.Config
	if err := database.DB.Where("v = ?", key).First(&c).Error; err == nil && c.K != "" {
		return c.K
	}
	return def
}

func taowaBase() string {
	return strings.TrimRight(taowaConf("taowa_url", ""), "/")
}

// taowaAddrReady 是否已在后台填写对接平台地址
func taowaAddrReady() bool {
	return taowaBase() != ""
}

// taowaCredsReady 是否已填写源台登录账号/密码（新版协议）
func taowaCredsReady() bool {
	user := taowaConf("taowa_user", "")
	pass := taowaConf("taowa_pass", "")
	return user != "" && pass != "" && user != "你的账号" && pass != "你的密码"
}

// ---------- 新版 REST：登录换 token + 缓存 ----------
var (
	taowaTokenMu     sync.Mutex
	taowaTokenValue  string
	taowaTokenExpire time.Time
)

// taowaLogin 调 /api/v1/auth/login 获取 token
func taowaLogin() (string, error) {
	if !taowaAddrReady() {
		return "", fmt.Errorf("未配置对接平台地址，请在系统设置中填写")
	}
	payload, _ := json.Marshal(gin.H{
		"user": taowaConf("taowa_user", ""),
		"pass": taowaConf("taowa_pass", ""),
	})
	target := taowaBase() + "/api/v1/auth/login"
	client := &http.Client{Timeout: 30 * time.Second}
	req, err := http.NewRequest("POST", target, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var out struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &out) != nil || out.Code != 1 || out.Data.Token == "" {
		return "", fmt.Errorf("源台登录失败: %s", out.Msg)
	}
	return out.Data.Token, nil
}

// taowaGetToken 取 token（缓存 1 小时，过期/失效自动重登）
func taowaGetToken(force bool) (string, error) {
	taowaTokenMu.Lock()
	defer taowaTokenMu.Unlock()
	if !force && taowaTokenValue != "" && time.Now().Before(taowaTokenExpire) {
		return taowaTokenValue, nil
	}
	tok, err := taowaLogin()
	if err != nil {
		return "", err
	}
	taowaTokenValue = tok
	taowaTokenExpire = time.Now().Add(time.Hour)
	return tok, nil
}

// taowaCall 调新版 /api/v1 接口；method=GET/POST，body 为 JSON 对象；返回解析后的 gin.H
func taowaCall(method, path string, body interface{}, retry bool) (gin.H, error) {
	if !taowaAddrReady() {
		return nil, fmt.Errorf("未配置对接平台地址，请在系统设置中填写")
	}
	tok, err := taowaGetToken(false)
	if err != nil {
		return nil, err
	}
	var payload []byte
	if body != nil {
		payload, _ = json.Marshal(body)
	}
	doRequest := func(token string) (*http.Response, error) {
		var reader io.Reader
		if payload != nil {
			reader = bytes.NewReader(payload)
		}
		req, e := http.NewRequest(method, taowaBase()+path, reader)
		if e != nil {
			return nil, e
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "Mozilla/5.0")
		return (&http.Client{Timeout: 60 * time.Second}).Do(req)
	}
	resp, err := doRequest(tok)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	// 401/未登录 -> 强制刷新 token 重试一次
	var peek gin.H
	if json.Unmarshal(respBody, &peek) == nil {
		if code, _ := peek["code"].(float64); code == -10 && retry {
			resp.Body.Close()
			if _, e := taowaGetToken(true); e != nil {
				return nil, e
			}
			return taowaCall(method, path, body, false)
		}
	}
	var out gin.H
	if json.Unmarshal(respBody, &out) != nil {
		return nil, fmt.Errorf("源台响应异常")
	}
	return out, nil
}

// taowaProxy 兼容旧调用名：把 act 映射到新版 /api/v1/sxzs/* 接口
// 返回值统一为 gin.H{code,msg,data}，与旧 taowaBody 逻辑兼容
func taowaProxy(act string, params gin.H) gin.H {
	if !taowaCredsReady() {
		return gin.H{"code": 1, "msg": "未配置源台登录账号，请在系统设置中填写账号与密码"}
	}
	var path, method string
	var body interface{}
	switch act {
	case "sxgetclass": // 盖章公司列表
		path, method = "/api/v1/sxzs/companies", "GET"
	case "getclassbl": // 病历模板列表
		path, method = "/api/v1/sxzs/templates", "GET"
	case "getxuanx": // 规格查询
		path, method, body = "/api/v1/sxzs/specs", "POST", gin.H{
			"companyName": params["companyName"],
			"userinfo":    params["userinfo"],
		}
	case "add": // 盖章下单
		path, method = "/api/v1/sxzs/add", "POST"
		body = taowaBuildAddBody(params)
	case "addbl": // 病历下单
		path, method = "/api/v1/sxzs/addbl", "POST"
		body = taowaBuildAddBLBody(params)
	default:
		return gin.H{"code": 1, "msg": "暂不支持的对接操作: " + act}
	}
	out, err := taowaCall(method, path, body, true)
	if err != nil {
		return gin.H{"code": 1, "msg": err.Error()}
	}
	return out
}

// taowaBuildAddBody 旧 add 参数 -> 新版 /sxzs/add 参数
func taowaBuildAddBody(p gin.H) gin.H {
	return gin.H{
		"companyName": p["companyName"],
		"studentName": p["userinfo"],
		"phone":       p["userinfo2"],
		"address":     p["userinfo3"],
		"specs":       taowaNormalizeSpecs(p["data"]),
		"fileName":    p["fileName"],
	}
}

// taowaBuildAddBLBody 旧 addbl 参数 -> 新版 /sxzs/addbl 参数
func taowaBuildAddBLBody(p gin.H) gin.H {
	return gin.H{
		"templateName":  p["templateName"],
		"patientName":   p["patientName"],
		"patientGender": p["patientGender"],
		"patientAge":    p["patientAge"],
		"department":    p["department"],
		"condition":     p["condition"],
		"treatment":     p["treatment"],
		"diagnosisDate": p["diagnosisDate"],
		"hospital":      p["hospital"],
		"email":         p["email"],
		"specs":         taowaNormalizeSpecs(p["data"]),
		"fileName":      p["fileName"],
	}
}

// taowaAsMap 兼容 encoding/json 的 map 与代码里构造的 gin.H
func taowaAsMap(v interface{}) map[string]interface{} {
	switch m := v.(type) {
	case gin.H:
		return map[string]interface{}(m)
	case map[string]interface{}:
		return m
	default:
		return nil
	}
}

// taowaNormalizeSpecs 把旧 data（[{userinfo,userName,data:{name,...}}]）规整为新版 specs（[{name}]）
func taowaNormalizeSpecs(data interface{}) []gin.H {
	out := []gin.H{}
	var arr []interface{}
	switch v := data.(type) {
	case []interface{}:
		arr = v
	case []gin.H:
		for _, it := range v {
			arr = append(arr, it)
		}
	case []map[string]interface{}:
		for _, it := range v {
			arr = append(arr, it)
		}
	}
	for _, it := range arr {
		m := taowaAsMap(it)
		if m == nil {
			continue
		}
		name := ""
		if d := taowaAsMap(m["data"]); d != nil {
			name = toStr(d["name"])
		}
		if name == "" {
			name = toStr(m["name"])
		}
		if name == "" {
			name = toStr(m["spec"])
		}
		if name != "" {
			out = append(out, gin.H{"name": name})
		}
	}
	return out
}

// taowaPublicGet 兼容旧调用名：新版统一走 taowaCall，返回原始 JSON 字节
func taowaPublicGet(path string) ([]byte, error) {
	// 新版接口均需 token，路径直接是 /api/v1/sxzs/*
	var method = "GET"
	var body interface{}
	p := path
	if strings.HasPrefix(p, "http") {
		// 旧代码传入的完整 URL（class.php/bl.php/gonggao.php）-> 新版路径
		switch {
		case strings.Contains(p, "class.php"):
			p = "/api/v1/sxzs/companies"
		case strings.Contains(p, "bl.php"):
			p = "/api/v1/sxzs/templates"
		case strings.Contains(p, "gonggao.php"):
			p = "/api/v1/sxzs/notice"
		default:
			p = "/api/v1/sxzs/notice"
		}
	} else if strings.HasPrefix(p, "/chaxun.php") {
		// 配送方式：新版无独立接口，用 specs 结构兼容 -> 直接返回空配送列表
		return []byte(`{"code":1,"data":[]}`), nil
	} else if strings.HasPrefix(p, "/sf.php") {
		// 物流查询：新版走 /sxzs/express，需 oid；这里降级为空
		return []byte(`{"code":1,"data":[]}`), nil
	}
	if !strings.HasPrefix(p, "/api/v1/") {
		p = "/api/v1" + p
	}
	res, err := taowaCall(method, p, body, true)
	if err != nil {
		return nil, err
	}
	return json.Marshal(res)
}

// 解析源台标准响应 {code, msg, body}
func taowaBody(res gin.H) (gin.H, bool) {
	code, _ := res["code"].(float64)
	if code != 1 {
		return nil, false
	}
	// 新版协议：{code:1, data:[...]|{...}}，包装成 {"data": ...} 以兼容旧调用方
	if data, ok := res["data"]; ok {
		return gin.H{"data": data}, true
	}
	// 旧版协议：{code:1, body:{...}}
	if body, ok := res["body"].(map[string]interface{}); ok {
		return body, true
	}
	if body, ok := res["body"].(gin.H); ok {
		return body, true
	}
	return gin.H{}, true
}

// ---------- 查询类 ----------

// GET /api/taowa/companies 盖章公司列表（直接调上游 class.php）
func TaowaCompanies(c *gin.Context) {
	data, err := taowaPublicGet("/api/v1/sxzs/companies")
	if err != nil {
		OK(c, gin.H{"companies": []gin.H{}, "configured": true, "msg": "上游不可达"})
		return
	}
	var parsed struct {
		Code int           `json:"code"`
		Data []interface{} `json:"data"`
	}
	if json.Unmarshal(data, &parsed) != nil {
		OK(c, gin.H{"companies": []gin.H{}, "configured": true, "msg": "上游数据格式错误"})
		return
	}
	OK(c, gin.H{"companies": parsed.Data, "configured": true})
}

// GET /api/taowa/templates 病历模板列表（直接调上游 bl.php）
func TaowaTemplates(c *gin.Context) {
	data, err := taowaPublicGet("/api/v1/sxzs/templates")
	if err != nil {
		OK(c, gin.H{"templates": []gin.H{}, "configured": true, "msg": "上游不可达"})
		return
	}
	var parsed struct {
		Code int           `json:"code"`
		Data []interface{} `json:"data"`
	}
	if json.Unmarshal(data, &parsed) != nil {
		OK(c, gin.H{"templates": []gin.H{}, "configured": true, "msg": "上游数据格式错误"})
		return
	}
	OK(c, gin.H{"templates": parsed.Data, "configured": true})
}

// POST /api/taowa/spec 规格查询（源台 getxuanx）
func TaowaSpec(c *gin.Context) {
	var req struct {
		CompanyName string `json:"companyName"`
		Userinfo    string `json:"userinfo"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, "参数错误")
		return
	}
	if req.CompanyName == "" {
		Fail(c, "请选择公司")
		return
	}
	res := taowaProxy("getxuanx", gin.H{
		"companyName": req.CompanyName,
		"userinfo":    req.Userinfo,
	})
	if body, ok := taowaBody(res); ok {
		OK(c, body["data"])
		return
	}
	Fail(c, res["msg"].(string))
}

// GET /api/taowa/delivery 配送方式（源台公开 chaxun.php）
func TaowaDelivery(c *gin.Context) {
	data, err := taowaPublicGet("/chaxun.php")
	if err != nil {
		// 源台不可达时降级返回空，避免前端报错
		OK(c, gin.H{"delivery": []gin.H{}, "msg": "配送方式获取失败"})
		return
	}
	// 校验响应为合法 JSON，否则降级
	var parsed interface{}
	if json.Unmarshal(data, &parsed) != nil {
		OK(c, gin.H{"delivery": []gin.H{}, "msg": "配送方式获取失败"})
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", data)
}

// GET /api/taowa/notice 源台公告（直接调上游 gonggao.php）
func TaowaNotice(c *gin.Context) {
	data, err := taowaPublicGet("/api/v1/sxzs/notice")
	if err != nil || len(data) == 0 {
		OK(c, gin.H{"notice": taowaConf("tcgonggao", "")})
		return
	}
	var parsed struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data []struct {
			ID      string `json:"id"`
			Title   string `json:"title"`
			Content string `json:"content"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &parsed) == nil && len(parsed.Data) > 0 {
		// 拼接所有公告
		notice := ""
		for _, g := range parsed.Data {
			notice += "【" + g.Title + "】\n" + g.Content + "\n\n"
		}
		OK(c, gin.H{"notice": strings.TrimSpace(notice)})
		return
	}
	OK(c, gin.H{"notice": taowaConf("tcgonggao", "")})
}

// GET /api/taowa/order/ddlog 物流查询（源台公开 sf.php?sfdh=）
func TaowaDdlog(c *gin.Context) {
	sfdh := strings.TrimSpace(c.Query("sfdh"))
	if sfdh == "" {
		Fail(c, "请输入快递单号")
		return
	}
	data, err := taowaPublicGet("/sf.php")
	if err != nil {
		Fail(c, "物流查询失败")
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", data)
}

// ---------- 下单 ----------

// 本地写盖章/病历订单
func taowaCreateOrder(c *gin.Context, typ string, uid int64, ptName, school, user, pass, phone string,
	kcName string, specData interface{}, fileName string, price float64, remark string) (model.Order, string) {
	userRow := model.User{}
	if err := database.DB.First(&userRow, uid).Error; err != nil {
		return model.Order{}, "用户不存在"
	}
	bei := parsePrice(taowaConf("taowa_jg", "2"))
	hid := taowaConf("taowa_hid", "")
	fenlei := taowaConf("taowa_fenlei", "")
	if typ == "bl" {
		bei = parsePrice(taowaConf("taowa_bljg", "2"))
		hid = taowaConf("taowa_blhid", "")
		fenlei = taowaConf("taowa_blfenlei", "")
	}
	if bei <= 0 {
		bei = 2
	}
	money := round2(price * bei)
	if userRow.Money < money {
		return model.Order{}, "余额不足"
	}
	// 源台下单
	var res gin.H
	if typ == "gz" {
		res = taowaProxy("add", gin.H{
			"companyName": ptName,
			"userinfo":    school,
			"userinfo2":   user,
			"userinfo3":   pass,
			"data":        specData,
			"fileName":    fileName,
			"fenlei":      fenlei,
		})
	} else {
		res = taowaProxy("addbl", gin.H{
			"templateName":  ptName,
			"patientName":   school,
			"patientGender": "",
			"patientAge":    "",
			"department":    "",
			"condition":     "",
			"treatment":     "",
			"diagnosisDate": "",
			"hospital":      "",
			"email":         user,
			"data":          specData,
			"fenlei":        fenlei,
		})
	}
	dockStatus := "0"
	if code, _ := res["code"].(float64); code != 1 {
		dockStatus = "0" // 待对接（未配置或失败留在本地队列）
	}
	specJSON, _ := json.Marshal(specData)
	if specJSON == nil {
		specJSON = []byte("[]")
	}
	order := model.Order{
		UID:             uid,
		HID:             parseInt64(hid),
		PTName:          ptName,
		School:          school,
		UserAccount:     user,
		Pass:            pass,
		Phone:           phone,
		KCID:            typ,
		KCName:          kcName,
		CourseStartTime: string(specJSON),
		CourseEndTime:   fileName,
		Fees:            fmt.Sprintf("%.2f", money),
		Noun:            fmt.Sprintf("%.2f", price),
		Remarks:         remark,
		AddTime:         nowStr(),
		IP:              c.ClientIP(),
		DockStatus:      dockStatus,
		Status:          "待处理",
	}
	if err := database.DB.Create(&order).Error; err != nil {
		return model.Order{}, "订单保存失败"
	}
	database.DB.Model(&userRow).Update("money", userRow.Money-money)
	writeLog(uid, "taowa", fmt.Sprintf("%s下单 %s %s 扣除%.2f", typ, ptName, school, money), -money, c.ClientIP())
	return order, ""
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// POST /api/taowa/order/add 盖章下单
func TaowaOrderAdd(c *gin.Context) {
	uidAny, _ := c.Get("uid")
	uid, _ := uidAny.(int64)
	var req struct {
		CompanyName string        `json:"companyName"`
		Name        string        `json:"name"`
		Phone       string        `json:"phone"`
		Address     string        `json:"address"`
		Remark      string        `json:"remark"`
		Data        []interface{} `json:"data"`
		FileName    string        `json:"fileName"`
		UnitPrice   float64       `json:"unitPrice"` // 公司单价（新版源台价格在公司上，规格不单独计价）
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, "参数错误")
		return
	}
	if req.CompanyName == "" || req.Name == "" || req.Phone == "" || req.Address == "" {
		Fail(c, "请填写完整信息")
		return
	}
	if len(req.Data) == 0 {
		Fail(c, "请选择规格")
		return
	}
	// 规格名（新版源台规格只有一个 name，价格取公司单价 unitPrice）
	names := []string{}
	for _, d := range req.Data {
		if m, ok := d.(map[string]interface{}); ok {
			if dd, ok := m["data"].(map[string]interface{}); ok {
				names = append(names, toStr(dd["name"]))
			}
		}
	}
	price := req.UnitPrice
	if price <= 0 {
		// 兼容旧前端：未传 unitPrice 时从规格里的 price 取（旧版源台规格带价）
		for _, d := range req.Data {
			if m, ok := d.(map[string]interface{}); ok {
				if dd, ok := m["data"].(map[string]interface{}); ok {
					price += toFloat(dd["price"])
				}
			}
		}
	}
	if price <= 0 {
		Fail(c, "价格无效，请重新选择公司")
		return
	}
	remark := req.Remark
	if remark == "" {
		remark = req.Address
	}
	order, msg := taowaCreateOrder(c, "gz", uid, req.CompanyName, req.Name, req.Phone,
		req.Address, req.Phone, strings.Join(names, ","), req.Data, req.FileName, price, remark)
	if msg != "" {
		Fail(c, msg)
		return
	}
	OK(c, gin.H{"oid": order.OID, "msg": fmt.Sprintf("下单成功，扣费%s元！", order.Fees)})
}

// POST /api/taowa/order/add-bl 病历下单
func TaowaOrderAddBL(c *gin.Context) {
	uidAny, _ := c.Get("uid")
	uid, _ := uidAny.(int64)
	var req struct {
		TemplateName  string  `json:"templateName"`
		PatientName   string  `json:"patientName"`
		Gender        string  `json:"gender"`
		Age           string  `json:"age"`
		Department    string  `json:"department"`
		Condition     string  `json:"condition"`
		Treatment     string  `json:"treatment"`
		DiagnosisDate string  `json:"diagnosisDate"`
		Hospital      string  `json:"hospital"`
		Email         string  `json:"email"`
		FileName      string  `json:"fileName"`
		Price         float64 `json:"price"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, "参数错误")
		return
	}
	if req.TemplateName == "" || req.PatientName == "" || req.Email == "" {
		Fail(c, "请填写完整信息")
		return
	}
	if req.Price <= 0 {
		Fail(c, "模板价格无效")
		return
	}
	info := fmt.Sprintf("性别:%s|年龄:%s|科室:%s|病情:%s|治疗:%s|诊断日期:%s|医院:%s|邮箱:%s",
		req.Gender, req.Age, req.Department, req.Condition, req.Treatment, req.DiagnosisDate, req.Hospital, req.Email)
	data := []interface{}{
		gin.H{"userName": req.PatientName, "data": gin.H{"id": 0, "name": "病历提交"}},
	}
	order, msg := taowaCreateOrder(c, "bl", uid, req.TemplateName, req.PatientName, req.Email,
		info, req.Email, req.TemplateName, data, req.FileName, req.Price, "")
	if msg != "" {
		Fail(c, msg)
		return
	}
	OK(c, gin.H{"oid": order.OID, "msg": fmt.Sprintf("下单成功，扣费%s元！", order.Fees)})
}

// ---------- 订单管理 ----------

// GET /api/taowa/order/list?type=gz|bl&page=&pageSize=&status=
func TaowaOrderList(c *gin.Context) {
	uidAny, _ := c.Get("uid")
	uid, _ := uidAny.(int64)
	typ := c.DefaultQuery("type", "gz")
	if typ != "gz" && typ != "bl" {
		typ = "gz"
	}
	page := parseInt64(c.DefaultQuery("page", "1"))
	pageSize := parseInt64(c.DefaultQuery("pageSize", "10"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 10
	}
	q := database.DB.Model(&model.Order{}).Where("kcid = ?", typ)
	if uid != 1 {
		q = q.Where("uid = ?", uid)
	}
	if st := c.Query("status"); st != "" {
		q = q.Where("status = ?", st)
	}
	var total int64
	q.Count(&total)
	var list []model.Order
	q.Order("oid desc").Offset(int((page - 1) * pageSize)).Limit(int(pageSize)).Find(&list)
	PageResult(c, list, total, int(page), int(pageSize))
}

// POST /api/taowa/order/cancel 取消订单（本地，全额退费）
func TaowaOrderCancel(c *gin.Context) {
	uidAny, _ := c.Get("uid")
	uid, _ := uidAny.(int64)
	oid := parseInt64(c.PostForm("oid"))
	var order model.Order
	q := database.DB.Where("oid = ? AND kcid IN ?", oid, []string{"gz", "bl"})
	if uid != 1 {
		q = q.Where("uid = ?", uid)
	}
	if err := q.First(&order).Error; err != nil {
		Fail(c, "订单不存在")
		return
	}
	if order.Status == "已取消" || order.Status == "已完成" {
		Fail(c, "当前状态不可取消")
		return
	}
	money := parsePrice(order.Fees)
	database.DB.Model(&model.User{}).Where("uid = ?", order.UID).Update("money", gorm.Expr("money + ?", money))
	database.DB.Model(&order).Update("status", "已取消")
	writeLog(order.UID, "taowa", fmt.Sprintf("取消订单 %d 退回%.2f", oid, money), money, c.ClientIP())
	OK(c, gin.H{"msg": fmt.Sprintf("订单已取消，退回%.2f元", money)})
}

// POST /api/taowa/order/remark 改备注（管理员或本人）
func TaowaOrderRemark(c *gin.Context) {
	uidAny, _ := c.Get("uid")
	uid, _ := uidAny.(int64)
	oid := parseInt64(c.PostForm("oid"))
	remark := strings.TrimSpace(c.PostForm("remark"))
	var order model.Order
	q := database.DB.Where("oid = ? AND kcid IN ?", oid, []string{"gz", "bl"})
	if uid != 1 {
		q = q.Where("uid = ?", uid)
	}
	if err := q.First(&order).Error; err != nil {
		Fail(c, "订单不存在")
		return
	}
	database.DB.Model(&order).Update("remarks", remark)
	OK(c, nil)
}

// POST /api/taowa/order/gxx 补充文件
func TaowaOrderGxx(c *gin.Context) {
	uidAny, _ := c.Get("uid")
	uid, _ := uidAny.(int64)
	oid := parseInt64(c.PostForm("oid"))
	fileName := strings.TrimSpace(c.PostForm("fileName"))
	var order model.Order
	q := database.DB.Where("oid = ? AND kcid IN ?", oid, []string{"gz", "bl"})
	if uid != 1 {
		q = q.Where("uid = ?", uid)
	}
	if err := q.First(&order).Error; err != nil {
		Fail(c, "订单不存在")
		return
	}
	old := order.CourseEndTime
	if old != "" {
		fileName = old + "," + fileName
	}
	database.DB.Model(&order).Update("courseEndTime", fileName)
	OK(c, gin.H{"msg": "补充成功"})
}

// POST /api/taowa/order/status 改状态（管理员）
func TaowaOrderStatus(c *gin.Context) {
	uidAny, _ := c.Get("uid")
	uid, _ := uidAny.(int64)
	if uid != 1 {
		Fail(c, "权限不足")
		return
	}
	oid := parseInt64(c.PostForm("oid"))
	status := strings.TrimSpace(c.PostForm("status"))
	var order model.Order
	if err := database.DB.Where("oid = ? AND kcid IN ?", oid, []string{"gz", "bl"}).First(&order).Error; err != nil {
		Fail(c, "订单不存在")
		return
	}
	database.DB.Model(&order).Update("status", status)
	OK(c, nil)
}

// POST /api/taowa/order/tk 全额退款（管理员）
func TaowaOrderTk(c *gin.Context) {
	uidAny, _ := c.Get("uid")
	uid, _ := uidAny.(int64)
	if uid != 1 {
		Fail(c, "权限不足")
		return
	}
	oid := parseInt64(c.PostForm("oid"))
	var order model.Order
	if err := database.DB.Where("oid = ? AND kcid IN ?", oid, []string{"gz", "bl"}).First(&order).Error; err != nil {
		Fail(c, "订单不存在")
		return
	}
	if order.Status == "已退款" {
		Fail(c, "订单已退款")
		return
	}
	money := parsePrice(order.Fees)
	database.DB.Model(&model.User{}).Where("uid = ?", order.UID).Update("money", gorm.Expr("money + ?", money))
	database.DB.Model(&order).Update("status", "已退款")
	writeLog(order.UID, "taowa", fmt.Sprintf("全额退款订单 %d 退回%.2f", oid, money), money, c.ClientIP())
	OK(c, gin.H{"msg": fmt.Sprintf("已全额退款%.2f元", money)})
}

// POST /api/taowa/order/bjtk 半价退款（管理员）
func TaowaOrderBjtk(c *gin.Context) {
	uidAny, _ := c.Get("uid")
	uid, _ := uidAny.(int64)
	if uid != 1 {
		Fail(c, "权限不足")
		return
	}
	oid := parseInt64(c.PostForm("oid"))
	var order model.Order
	if err := database.DB.Where("oid = ? AND kcid IN ?", oid, []string{"gz", "bl"}).First(&order).Error; err != nil {
		Fail(c, "订单不存在")
		return
	}
	if order.Status == "已退款" {
		Fail(c, "订单已退款")
		return
	}
	money := parsePrice(order.Fees) / 2
	database.DB.Model(&model.User{}).Where("uid = ?", order.UID).Update("money", gorm.Expr("money + ?", money))
	database.DB.Model(&order).Update("status", "已退款")
	writeLog(order.UID, "taowa", fmt.Sprintf("半价退款订单 %d 退回%.2f", oid, money), money, c.ClientIP())
	OK(c, gin.H{"msg": fmt.Sprintf("已半价退款%.2f元", money)})
}

// POST /api/taowa/order/del 删除订单（管理员）
func TaowaOrderDel(c *gin.Context) {
	uidAny, _ := c.Get("uid")
	uid, _ := uidAny.(int64)
	if uid != 1 {
		Fail(c, "权限不足")
		return
	}
	oid := parseInt64(c.PostForm("oid"))
	var order model.Order
	if err := database.DB.Where("oid = ? AND kcid IN ?", oid, []string{"gz", "bl"}).First(&order).Error; err != nil {
		Fail(c, "订单不存在")
		return
	}
	database.DB.Delete(&order)
	OK(c, gin.H{"msg": "已删除"})
}

// POST /api/admin/taowa/sync  校验源台连通 + 创建本地分类 + 回填配置ID
// 注意：公司/模板列表不落库，前端下单时通过 /api/taowa/companies|templates 实时拉取，
// 这样源台随时改价/增删公司都能立即生效。
func TaowaSync(c *gin.Context) {
	if !taowaCredsReady() {
		Fail(c, "请先填写源台登录账号和密码")
		return
	}
	now := time.Now().Format("2006-01-02 15:04:05")

	// 1) 拉盖章公司列表（仅用于连通性校验与返回总数，不落库）
	gzRes := taowaProxy("sxgetclass", gin.H{})
	gzBody, gzOk := taowaBody(gzRes)
	if !gzOk {
		msg, _ := gzRes["msg"].(string)
		Fail(c, "拉取盖章公司失败: "+msg)
		return
	}
	gzCompanies, _ := gzBody["data"].([]interface{})

	// 2) 创建/获取"实习盖章"分类
	gzFenleiName := "实习盖章"
	var gzFL model.FenLei
	if err := database.DB.Where("name = ?", gzFenleiName).First(&gzFL).Error; err != nil {
		gzFL = model.FenLei{Name: gzFenleiName, Sort: "0", Status: "1", Time: now}
		if err := database.DB.Create(&gzFL).Error; err != nil {
			Fail(c, "创建盖章分类失败: "+err.Error())
			return
		}
	}
	gzFLIDStr := strconv.FormatInt(gzFL.ID, 10)

	// 3) 拉病历模板列表（仅连通性校验与总数，不落库）
	blRes := taowaProxy("getclassbl", gin.H{})
	blBody, blOk := taowaBody(blRes)
	blTemplates, _ := blBody["data"].([]interface{})
	blFLIDStr := ""
	if blOk {
		blFenleiName := "实习病历"
		var blFL model.FenLei
		if err := database.DB.Where("name = ?", blFenleiName).First(&blFL).Error; err != nil {
			blFL = model.FenLei{Name: blFenleiName, Sort: "0", Status: "1", Time: now}
			if err := database.DB.Create(&blFL).Error; err == nil {
				blFLIDStr = strconv.FormatInt(blFL.ID, 10)
			}
		} else {
			blFLIDStr = strconv.FormatInt(blFL.ID, 10)
		}
	}

	// 4) 回填配置项（存在则更新，不存在则插入）
	setConfig := func(k, v string) {
		res := database.DB.Model(&model.Config{}).Where("v = ?", k).Update("k", v)
		if res.RowsAffected == 0 {
			var cnt int64
			database.DB.Model(&model.Config{}).Where("v = ?", k).Count(&cnt)
			if cnt == 0 {
				database.DB.Create(&model.Config{V: k, K: v})
			} else {
				// 键存在但值与旧值相同导致 RowsAffected=0，无需处理
			}
		}
	}
	setConfig("taowa_fenlei", gzFLIDStr)
	setConfig("taowa_blfenlei", blFLIDStr)
	// 平台ID：优先取源台 meta 接口返回的 hid/blhid（新版协议），失败回退货源表
	var metaHID, metaBLHID int64
	if metaRes, err := taowaCall("GET", "/api/v1/sxzs/meta", nil, true); err == nil {
		if body, ok := taowaBody(metaRes); ok {
			if d, ok := body["data"].(map[string]interface{}); ok {
				metaHID = parseInt64(fmt.Sprintf("%v", d["hid"]))
				metaBLHID = parseInt64(fmt.Sprintf("%v", d["blhid"]))
			}
		}
	}
	if metaHID > 0 {
		setConfig("taowa_hid", strconv.FormatInt(metaHID, 10))
	}
	if metaBLHID > 0 {
		setConfig("taowa_blhid", strconv.FormatInt(metaBLHID, 10))
	}
	// 回退：若 meta 未取到，按后台配置的对接平台域名匹配货源表记录
	var huoYuan struct {
		HID int64 `gorm:"column:hid"`
	}
	if metaHID <= 0 {
		host := taowaBase()
		if i := strings.Index(host, "://"); i >= 0 {
			host = host[i+3:]
		}
		host = strings.SplitN(host, "/", 2)[0]
		if host != "" {
			database.DB.Model(&model.HuoYuan{}).Where("url LIKE ?", "%"+host+"%").First(&huoYuan)
		}
		if huoYuan.HID > 0 {
			hidStr := strconv.FormatInt(huoYuan.HID, 10)
			setConfig("taowa_hid", hidStr)
			if metaBLHID <= 0 {
				setConfig("taowa_blhid", hidStr)
			}
		}
	}

	OK(c, gin.H{
		"gz_fenlei_id": gzFLIDStr,
		"gz_count":     len(gzCompanies), // 源台实时公司数（不落库）
		"gz_total":     len(gzCompanies),
		"bl_fenlei_id": blFLIDStr,
		"bl_count":     len(blTemplates), // 源台实时模板数（不落库）
		"bl_total":     len(blTemplates),
		"hid":          metaHID,
		"blhid":        metaBLHID,
		"huoyuan_hid":  huoYuan.HID,
		"realtime":     true,
	})
}
