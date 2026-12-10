package handler

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"wk-go/internal/database"
	"wk-go/internal/model"
)

/* ============================================================
 * 对外二级源台 API
 *
 * 入口：POST/GET /api/partner.php  或  /open/partner
 * 鉴权：uid + key（沿用 qingka_wangke_user.key，key="0" 表示未开通）
 * 参数：支持 application/json、application/x-www-form-urlencoded、URL query
 * 响应：{code: 1, msg: "...", data: {...}}，成功 code=1
 *
 * act 一览：
 *   balance / getmoney                 查余额
 *   products / getclass                查商品与源台（网课分类、盖章公司、病历模板、打卡平台价）
 *   price / getprice                   查价（需 business=gz|bl|daka）
 *   gz_add / seal_add                  盖章下单
 *   gz_order / gz_list                 盖章订单列表
 *   bl_add / case_add                  病历下单
 *   bl_order / bl_list                 病历订单列表
 *   daka_add / checkin_add             打卡下单
 *   daka_order / daka_list             打卡订单列表
 *   cancel / refund                    取消/退款（需 business=gz|bl|daka 与 oid/id）
 *   add / order / list                 通用别名（用 business 指定业务）
 * ============================================================ */

var partnerDakaNames = map[string]string{
	"zxjy": "职校家园", "qzt": "黔职通", "xyb": "校友帮", "gxy": "工学云",
	"xxy": "习讯云", "xxt": "学习通", "hzj": "慧职教", "gxzy": "广西职业",
	"jxzhjy": "江西智慧教育", "cxy": "成学云", "bx": "博行",
}

var partnerDakaPlatforms = []string{"zxjy", "qzt", "xyb", "gxy", "xxy", "xxt", "hzj", "gxzy", "jxzhjy", "cxy", "bx"}

// PartnerAPI 对外统一入口
func PartnerAPI(c *gin.Context) {
	form := partnerParams(c)
	act := strings.ToLower(strings.TrimSpace(partnerFirst(form, "act")))
	user := partnerAuth(c, form)
	if user == nil {
		return
	}

	switch act {
	case "balance", "getmoney":
		partnerOK(c, gin.H{
			"uid":      user.UID,
			"money":    round2(user.Money),
			"addprice": user.AddPrice,
		}, "查询成功")

	case "products", "getclass":
		partnerProducts(c, *user)

	case "price", "getprice":
		partnerPrice(c, *user, form)

	case "gz_add", "seal_add", "stamp_add":
		partnerGZAdd(c, user, form)
	case "gz_order", "gz_list", "seal_order":
		partnerTaowaOrderList(c, user, form, "gz")

	case "bl_add", "case_add", "medical_add":
		partnerBLAdd(c, user, form)
	case "bl_order", "bl_list", "case_order":
		partnerTaowaOrderList(c, user, form, "bl")

	case "daka_add", "checkin_add":
		partnerInternal(c, dakaAddOrder(form, *user), "打卡下单失败")
	case "daka_order", "daka_list", "checkin_order":
		partnerInternal(c, dakaOrderList(form, *user), "打卡订单查询失败")

	case "cancel", "refund":
		partnerCancel(c, user, form)

	case "add":
		switch partnerBusiness(form) {
		case "gz":
			partnerGZAdd(c, user, form)
		case "bl":
			partnerBLAdd(c, user, form)
		case "daka":
			partnerInternal(c, dakaAddOrder(form, *user), "打卡下单失败")
		default:
			partnerErr(c, 0, "请指定 business=gz|bl|daka")
		}

	case "order", "list":
		switch partnerBusiness(form) {
		case "gz", "bl":
			partnerTaowaOrderList(c, user, form, partnerBusiness(form))
		case "daka":
			partnerInternal(c, dakaOrderList(form, *user), "打卡订单查询失败")
		default:
			partnerErr(c, 0, "请指定 business=gz|bl|daka")
		}

	default:
		partnerErr(c, 0, "未知操作: "+act)
	}
}

// ---------- 通用工具 ----------

func partnerOK(c *gin.Context, data interface{}, msg string) {
	if msg == "" {
		msg = "success"
	}
	c.JSON(http.StatusOK, gin.H{"code": 1, "msg": msg, "data": data})
}

func partnerErr(c *gin.Context, code int, msg string) {
	c.JSON(http.StatusOK, gin.H{"code": code, "msg": msg, "data": nil})
}

// partnerInternal 把内部 code=0 成功协议转换为对外 code=1 协议
func partnerInternal(c *gin.Context, res gin.H, failMsg string) {
	if res == nil {
		partnerErr(c, 0, failMsg)
		return
	}
	msg := toStr(res["msg"])
	if toFloat(res["code"]) == 0 {
		if msg == "" {
			msg = "查询成功"
		}
		data := res["data"]
		if data == nil {
			data = gin.H{}
		}
		partnerOK(c, data, msg)
		return
	}
	if msg == "" {
		msg = failMsg
	}
	partnerErr(c, 0, msg)
}

// partnerParams 合并 URL query 与 body（JSON 优先）
func partnerParams(c *gin.Context) gin.H {
	form := gin.H{}
	for k, v := range c.Request.URL.Query() {
		if len(v) > 0 {
			form[k] = v[0]
		}
	}
	if c.Request.Method != http.MethodPost {
		return form
	}
	ct := c.GetHeader("Content-Type")
	if strings.Contains(ct, "application/json") {
		var body gin.H
		if err := c.ShouldBindJSON(&body); err == nil {
			for k, v := range body {
				form[k] = v
			}
		}
		return form
	}
	_ = c.Request.ParseForm()
	for k, v := range c.Request.PostForm {
		if len(v) > 0 {
			form[k] = v[0]
		}
	}
	return form
}

func partnerAuth(c *gin.Context, form gin.H) *model.User {
	uid := partnerFirst(form, "uid")
	key := partnerFirst(form, "key", "apikey", "api_key")
	if uid == "" || key == "" {
		partnerErr(c, 0, "uid 和 key 不能为空")
		return nil
	}
	var user model.User
	if err := database.DB.Where("uid = ?", uid).First(&user).Error; err != nil {
		partnerErr(c, -1, "用户不存在")
		return nil
	}
	if user.Key == "" || user.Key == "0" {
		partnerErr(c, -1, "你还没有开通接口哦")
		return nil
	}
	if user.Key != key {
		partnerErr(c, -2, "密匙错误")
		return nil
	}
	return &user
}

func partnerFirst(form gin.H, keys ...string) string {
	for _, k := range keys {
		v, ok := form[k]
		if !ok || v == nil {
			continue
		}
		switch arr := v.(type) {
		case []interface{}:
			if len(arr) > 0 {
				if s := strings.TrimSpace(toStr(arr[0])); s != "" {
					return s
				}
			}
		case []string:
			if len(arr) > 0 {
				if s := strings.TrimSpace(arr[0]); s != "" {
					return s
				}
			}
		default:
			if s := strings.TrimSpace(toStr(v)); s != "" {
				return s
			}
		}
	}
	return ""
}

func partnerBusiness(form gin.H) string {
	b := strings.ToLower(partnerFirst(form, "business", "biz", "type"))
	switch b {
	case "gz", "seal", "stamp", "stamped":
		return "gz"
	case "bl", "case", "medical", "bingli":
		return "bl"
	case "daka", "dk", "checkin", "clockin":
		return "daka"
	default:
		return b
	}
}

func partnerDakaPriceMap(user model.User) gin.H {
	data := gin.H{}
	for _, p := range partnerDakaPlatforms {
		data[p] = gin.H{
			"name":  partnerDakaNames[p],
			"price": dakaQPrice(p, user.AddPrice),
			"yuan":  dakaPlatformPrice(p),
		}
	}
	return data
}

// ---------- 查询类 ----------

func partnerProducts(c *gin.Context, user model.User) {
	var classes []model.Class
	database.DB.Where("status = 1").Order("sort asc, cid asc").Find(&classes)
	classList := make([]gin.H, 0, len(classes))
	for _, cls := range classes {
		classList = append(classList, gin.H{"cid": cls.CID, "name": cls.Name, "price": cls.Price})
	}
	gzList, _ := partnerTaowaList("gz")
	blList, _ := partnerTaowaList("bl")
	partnerOK(c, gin.H{
		"classes":      classList,
		"daka":         partnerDakaPriceMap(user),
		"gz_companies": gzList,
		"bl_templates": blList,
	}, "查询成功")
}

func partnerTaowaList(kind string) ([]map[string]interface{}, string) {
	act := "sxgetclass"
	if kind == "bl" {
		act = "getclassbl"
	}
	res := taowaProxy(act, gin.H{})
	body, ok := taowaBody(res)
	if !ok {
		return []map[string]interface{}{}, toStr(res["msg"])
	}
	raw, _ := body["data"].([]interface{})
	out := make([]map[string]interface{}, 0, len(raw))
	for _, it := range raw {
		if m := taowaAsMap(it); m != nil {
			out = append(out, m)
		}
	}
	return out, ""
}

func partnerFindTaowa(list []map[string]interface{}, name string) map[string]interface{} {
	for _, row := range list {
		if toStr(row["name"]) == name {
			return row
		}
	}
	lower := strings.ToLower(name)
	for _, row := range list {
		if strings.Contains(strings.ToLower(toStr(row["name"])), lower) {
			return row
		}
	}
	return nil
}

func partnerPrice(c *gin.Context, user model.User, form gin.H) {
	switch partnerBusiness(form) {
	case "gz":
		name := partnerFirst(form, "companyName", "company", "ptName", "name")
		if name == "" {
			partnerErr(c, 0, "请传 companyName")
			return
		}
		list, msg := partnerTaowaList("gz")
		if msg != "" {
			partnerErr(c, 0, "查询源台失败："+msg)
			return
		}
		row := partnerFindTaowa(list, name)
		if row == nil {
			partnerErr(c, 0, "公司不存在或已下架")
			return
		}
		unit := toFloat(row["price"])
		bei := parsePrice(taowaConf("taowa_jg", "2"))
		if bei <= 0 {
			bei = 2
		}
		partnerOK(c, gin.H{
			"business":  "gz",
			"name":      name,
			"unitPrice": round2(unit),
			"multiple":  bei,
			"price":     round2(unit * bei),
			"source":    row,
		}, "查询成功")

	case "bl":
		name := partnerFirst(form, "templateName", "template", "ptName", "name")
		if name == "" {
			partnerErr(c, 0, "请传 templateName")
			return
		}
		list, msg := partnerTaowaList("bl")
		if msg != "" {
			partnerErr(c, 0, "查询源台失败："+msg)
			return
		}
		row := partnerFindTaowa(list, name)
		if row == nil {
			partnerErr(c, 0, "模板不存在或已下架")
			return
		}
		unit := toFloat(row["price"])
		bei := parsePrice(taowaConf("taowa_bljg", "2"))
		if bei <= 0 {
			bei = 2
		}
		partnerOK(c, gin.H{
			"business":  "bl",
			"name":      name,
			"unitPrice": round2(unit),
			"multiple":  bei,
			"price":     round2(unit * bei),
			"source":    row,
		}, "查询成功")

	case "daka":
		platform := partnerFirst(form, "platform", "pt", "product")
		if platform == "" {
			partnerErr(c, 0, "请传 platform")
			return
		}
		unit := dakaQPrice(platform, user.AddPrice)
		data := gin.H{
			"business": "daka",
			"platform": platform,
			"name":     partnerDakaNames[platform],
			"price":    unit,
			"yuan":     dakaPlatformPrice(platform),
		}
		if endTime := partnerFirst(form, "end_time", "endTime"); endTime != "" {
			week := partnerFirst(form, "check_week", "checkWeek")
			if week == "" {
				week = "0,1,2,3,4,5,6"
			}
			day := dakaCalcDays(time.Now(), endTime, week)
			data["day"] = day
			data["total"] = round2(unit * float64(day))
		}
		partnerOK(c, data, "查询成功")

	default:
		partnerErr(c, 0, "请指定 business=gz|bl|daka")
	}
}

// ---------- 盖章 / 病历下单 ----------

func partnerSpecItem(it interface{}, fallbackName string) map[string]interface{} {
	m := taowaAsMap(it)
	if m == nil {
		name := strings.TrimSpace(toStr(it))
		if name == "" {
			return nil
		}
		return map[string]interface{}{
			"userinfo": fallbackName,
			"userName": fallbackName,
			"data":     map[string]interface{}{"name": name},
		}
	}
	nested := taowaAsMap(m["data"])
	name := ""
	if nested != nil {
		name = toStr(nested["name"])
	}
	if name == "" {
		name = toStr(m["name"])
	}
	if name == "" {
		name = toStr(m["spec"])
	}
	if name == "" {
		return nil
	}
	if nested == nil {
		nested = map[string]interface{}{}
	}
	nested["name"] = name
	if _, exists := nested["id"]; !exists {
		if idv, exists := m["id"]; exists {
			nested["id"] = idv
		}
	}
	res := map[string]interface{}{}
	for k, v := range m {
		res[k] = v
	}
	res["data"] = nested
	if strings.TrimSpace(toStr(res["userName"])) == "" {
		res["userName"] = fallbackName
	}
	if strings.TrimSpace(toStr(res["userinfo"])) == "" {
		res["userinfo"] = fallbackName
	}
	return res
}

func partnerSpecs(form gin.H, fallbackName string) []interface{} {
	raw := form["data"]
	if raw == nil {
		raw = form["specs"]
	}
	if raw == nil {
		raw = form["spec"]
	}
	out := []interface{}{}
	switch v := raw.(type) {
	case string:
		for _, name := range strings.Split(v, ",") {
			if item := partnerSpecItem(strings.TrimSpace(name), fallbackName); item != nil {
				out = append(out, item)
			}
		}
	case []interface{}:
		for _, it := range v {
			if item := partnerSpecItem(it, fallbackName); item != nil {
				out = append(out, item)
			}
		}
	case []string:
		for _, s := range v {
			if item := partnerSpecItem(s, fallbackName); item != nil {
				out = append(out, item)
			}
		}
	default:
		if item := partnerSpecItem(raw, fallbackName); item != nil {
			out = append(out, item)
		}
	}
	return out
}

func partnerSpecNames(specs []interface{}) string {
	names := []string{}
	for _, it := range specs {
		m := taowaAsMap(it)
		if m == nil {
			continue
		}
		if nested := taowaAsMap(m["data"]); nested != nil {
			names = append(names, toStr(nested["name"]))
		}
	}
	return strings.Join(names, ",")
}

func partnerGZAdd(c *gin.Context, user *model.User, form gin.H) {
	company := partnerFirst(form, "companyName", "company", "ptName")
	name := partnerFirst(form, "name", "studentName", "userName", "customerName")
	phone := partnerFirst(form, "phone", "mobile", "tel")
	address := partnerFirst(form, "address", "addr")
	if company == "" || name == "" || phone == "" || address == "" {
		partnerErr(c, 0, "请填写 companyName/name/phone/address")
		return
	}
	specs := partnerSpecs(form, name)
	if len(specs) == 0 {
		partnerErr(c, 0, "请选择规格 data/specs")
		return
	}
	list, msg := partnerTaowaList("gz")
	if msg != "" {
		partnerErr(c, 0, "查询源台失败："+msg)
		return
	}
	row := partnerFindTaowa(list, company)
	if row == nil {
		partnerErr(c, 0, "公司不存在或已下架")
		return
	}
	unit := toFloat(row["price"])
	if unit <= 0 {
		partnerErr(c, 0, "公司价格无效")
		return
	}
	order, errMsg := taowaCreateOrder(c, "gz", user.UID, company, name, phone, address, phone,
		partnerSpecNames(specs), specs, partnerFirst(form, "fileName", "file"), unit,
		partnerFirst(form, "remark", "remarks"))
	if errMsg != "" {
		partnerErr(c, 0, errMsg)
		return
	}
	partnerOK(c, gin.H{"oid": order.OID, "fees": order.Fees}, "下单成功，扣费"+order.Fees+"元")
}

func partnerBLAdd(c *gin.Context, user *model.User, form gin.H) {
	template := partnerFirst(form, "templateName", "template", "ptName")
	patient := partnerFirst(form, "patientName", "name", "userName")
	email := partnerFirst(form, "email", "qq", "user")
	if template == "" || patient == "" || email == "" {
		partnerErr(c, 0, "请填写 templateName/patientName/email")
		return
	}
	list, msg := partnerTaowaList("bl")
	if msg != "" {
		partnerErr(c, 0, "查询源台失败："+msg)
		return
	}
	row := partnerFindTaowa(list, template)
	if row == nil {
		partnerErr(c, 0, "模板不存在或已下架")
		return
	}
	price := toFloat(row["price"])
	if price <= 0 {
		partnerErr(c, 0, "模板价格无效")
		return
	}
	info := fmt.Sprintf("性别:%s|年龄:%s|科室:%s|病情:%s|治疗:%s|诊断日期:%s|医院:%s|邮箱:%s",
		partnerFirst(form, "gender"), partnerFirst(form, "age"), partnerFirst(form, "department"),
		partnerFirst(form, "condition"), partnerFirst(form, "treatment"), partnerFirst(form, "diagnosisDate"),
		partnerFirst(form, "hospital"), email)
	specs := []interface{}{
		map[string]interface{}{
			"userName": patient,
			"data":     map[string]interface{}{"id": 0, "name": "病历提交"},
		},
	}
	order, errMsg := taowaCreateOrder(c, "bl", user.UID, template, patient, email, info, email, template,
		specs, partnerFirst(form, "fileName", "file"), price, "")
	if errMsg != "" {
		partnerErr(c, 0, errMsg)
		return
	}
	partnerOK(c, gin.H{"oid": order.OID, "fees": order.Fees}, "下单成功，扣费"+order.Fees+"元")
}

func partnerTaowaOrderList(c *gin.Context, user *model.User, form gin.H, typ string) {
	page := parseInt64(partnerFirst(form, "page", "pageNum"))
	if page < 1 {
		page = 1
	}
	pageSize := parseInt64(partnerFirst(form, "pageSize", "limit"))
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	q := database.DB.Model(&model.Order{}).Where("uid = ? AND kcid = ?", user.UID, typ)
	if oid := partnerFirst(form, "oid", "id"); oid != "" {
		q = q.Where("oid = ?", parseInt64(oid))
	}
	if status := partnerFirst(form, "status"); status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	q.Count(&total)
	var list []model.Order
	q.Order("oid desc").Offset(int((page - 1) * pageSize)).Limit(int(pageSize)).Find(&list)
	partnerOK(c, gin.H{"list": list, "total": total, "page": page, "pageSize": pageSize}, "查询成功")
}

// ---------- 取消 / 退款 ----------

func partnerCancel(c *gin.Context, user *model.User, form gin.H) {
	business := partnerBusiness(form)
	id := partnerFirst(form, "oid", "id")
	if id == "" {
		partnerErr(c, 0, "请传 oid/id")
		return
	}
	switch business {
	case "gz", "bl":
		oid := parseInt64(id)
		var order model.Order
		q := database.DB.Where("oid = ? AND kcid IN ?", oid, []string{"gz", "bl"})
		if user.UID != 1 {
			q = q.Where("uid = ?", user.UID)
		}
		if err := q.First(&order).Error; err != nil {
			partnerErr(c, 0, "订单不存在")
			return
		}
		if order.Status == "已取消" || order.Status == "已完成" {
			partnerErr(c, 0, "当前状态不可取消")
			return
		}
		money := parsePrice(order.Fees)
		database.DB.Model(&model.User{}).Where("uid = ?", order.UID).Update("money", gorm.Expr("money + ?", money))
		database.DB.Model(&order).Update("status", "已取消")
		writeLog(order.UID, "partner", fmt.Sprintf("取消订单 %d 退回%.2f", oid, money), money, c.ClientIP())
		partnerOK(c, gin.H{"oid": oid, "status": "已取消", "refund": round2(money)}, "订单已取消")

	case "daka":
		partnerInternal(c, dakaDeleteOrder(gin.H{"id": id}, *user), "取消成功")

	default:
		partnerErr(c, 0, "请指定 business=gz|bl|daka")
	}
}
