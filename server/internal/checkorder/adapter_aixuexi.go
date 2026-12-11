package checkorder

import (
	"fmt"
	"strconv"
	"strings"
	"wk-go/internal/model"
)

// AdapterAiXueXi 爱学习 REST 接口
// 文档：/api/get 查课、/api/add 下单、/api/query 查进度、/api/refresh 更新进度、
// /api/reset 补单、/api/stop 暂停、/api/update 修改、/api/getcate 分类、
// /api/getclass 课程、/api/getinfo 信息、/api/submitWork 提交工单、/api/queryWork 查询工单
type AdapterAiXueXi struct{}

// base 未写协议时默认 https（该类面板普遍强制 TLS，走 http 会被 301 丢表单体）
func (a *AdapterAiXueXi) base(huo *model.HuoYuan) string {
	raw := strings.TrimRight(huo.URL, "/")
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	return "https://" + raw
}

// key 平台 KEY：优先 Token 字段，兼容老习惯填在密码栏
func (a *AdapterAiXueXi) key(huo *model.HuoYuan) string {
	if huo.Token != "" {
		return huo.Token
	}
	return huo.Pass
}

// post 统一发起 POST 表单请求，自动带上平台 token
func (a *AdapterAiXueXi) post(huo *model.HuoYuan, path string, data map[string]string) map[string]interface{} {
	params := map[string]string{}
	for k, v := range data {
		params[k] = v
	}
	if key := a.key(huo); key != "" {
		params["token"] = key
	}
	body, err := httpPostForm(a.base(huo)+path, params, huo.Cookie)
	if err != nil {
		return map[string]interface{}{"code": float64(-1), "msg": "网络错误: " + err.Error()}
	}
	return parseJSON(body)
}

// aiCode 解析返回的 code（数字或字符串）
func aiCode(m map[string]interface{}) int {
	switch v := m["code"].(type) {
	case float64:
		return int(v)
	case string:
		n, _ := strconv.Atoi(v)
		return n
	}
	return -999
}

func aiMsg(m map[string]interface{}) string {
	if s, ok := m["msg"].(string); ok && s != "" {
		return s
	}
	return "接口返回异常"
}

// aiList 把 data 数组转成对象列表
func aiList(v interface{}) []map[string]interface{} {
	list, _ := v.([]interface{})
	out := make([]map[string]interface{}, 0, len(list))
	for _, item := range list {
		if obj, ok := item.(map[string]interface{}); ok {
			out = append(out, obj)
		}
	}
	return out
}

// Query 课程查询 POST /api/get
func (a *AdapterAiXueXi) Query(huo *model.HuoYuan, noun, school, user, pass string) *QueryResult {
	m := a.post(huo, "/api/get", map[string]string{
		"platform": noun,
		"school":   school,
		"user":     user,
		"pass":     pass,
	})
	if aiCode(m) != 1 {
		return &QueryResult{Code: -1, Msg: aiMsg(m)}
	}
	r := &QueryResult{Code: 1, Msg: "查询成功"}
	if msg, ok := m["msg"].(string); ok && msg != "" {
		r.Msg = msg
	}
	for _, obj := range aiList(m["data"]) {
		c := Course{ID: anyToStr(obj["id"]), Name: anyToStr(obj["name"])}
		if c.Name != "" {
			r.Data = append(r.Data, c)
		}
	}
	r.UserName = anyToStr(m["userName"])
	return r
}

// Add 课程下单 POST /api/add
// score/time/speed/exam_submit/exam_time 等选填项不传，交由平台默认值处理
func (a *AdapterAiXueXi) Add(huo *model.HuoYuan, noun, school, user, pass, kcid, kcname string) *AddResult {
	m := a.post(huo, "/api/add", map[string]string{
		"platform": noun,
		"school":   school,
		"user":     user,
		"pass":     pass,
		"kcname":   kcname,
		"kcid":     kcid,
	})
	if aiCode(m) != 1 {
		return &AddResult{Code: -1, Msg: aiMsg(m)}
	}
	msg := "提交成功"
	if s, ok := m["msg"].(string); ok && s != "" {
		msg = s
	}
	return &AddResult{Code: 1, Msg: msg, YID: anyToStr(m["id"])}
}

// Progress 查询进度 POST /api/query（按账号查全部订单）
func (a *AdapterAiXueXi) Progress(huo *model.HuoYuan, user string) []ProgressItem {
	return a.progressBy(huo, user)
}

func (a *AdapterAiXueXi) progressBy(huo *model.HuoYuan, user string) []ProgressItem {
	m := a.post(huo, "/api/query", map[string]string{"username": user})
	if aiCode(m) != 1 {
		return nil
	}
	var items []ProgressItem
	for _, obj := range aiList(m["data"]) {
		p := ProgressItem{
			YID:         anyToStr(obj["id"]),
			KCName:      anyToStr(obj["kcname"]),
			User:        anyToStr(obj["user"]),
			StatusText:  anyToStr(obj["status"]),
			Process:     anyToStr(obj["process"]),
			Remarks:     anyToStr(obj["remarks"]),
			KCStartTime: anyToStr(obj["courseStartTime"]),
			KCEndTime:   anyToStr(obj["courseEndTime"]),
			KSStartTime: anyToStr(obj["examStartTime"]),
			KSEndTime:   anyToStr(obj["examEndTime"]),
		}
		if p.User == "" {
			p.User = user
		}
		items = append(items, p)
	}
	return items
}

// Retry 课程补单 POST /api/reset（缺少账号时仅传订单 ID）
func (a *AdapterAiXueXi) Retry(huo *model.HuoYuan, yid string) *RetryResult {
	return a.retry(huo, yid, "")
}

// RetryByOrder 带下单账号的补单，接口要求 id + username
func (a *AdapterAiXueXi) RetryByOrder(huo *model.HuoYuan, o *model.Order) *RetryResult {
	return a.retry(huo, o.YID, o.UserAccount)
}

func (a *AdapterAiXueXi) retry(huo *model.HuoYuan, yid, username string) *RetryResult {
	if yid == "" {
		return &RetryResult{Code: -1, Msg: "缺少上游订单ID，请先同步进度"}
	}
	data := map[string]string{"id": yid}
	if username != "" {
		data["username"] = username
	}
	m := a.post(huo, "/api/reset", data)
	if aiCode(m) != 1 {
		return &RetryResult{Code: -1, Msg: aiMsg(m)}
	}
	return &RetryResult{Code: 1, Msg: aiMsg(m)}
}

// Stop 暂停订单 POST /api/stop
func (a *AdapterAiXueXi) Stop(huo *model.HuoYuan, yid, username string) *RetryResult {
	if yid == "" {
		return &RetryResult{Code: -1, Msg: "缺少上游订单ID"}
	}
	data := map[string]string{"id": yid}
	if username != "" {
		data["username"] = username
	}
	m := a.post(huo, "/api/stop", data)
	if aiCode(m) != 1 {
		return &RetryResult{Code: -1, Msg: aiMsg(m)}
	}
	return &RetryResult{Code: 1, Msg: aiMsg(m)}
}

// UpdatePass 修改订单（新密码）POST /api/update
func (a *AdapterAiXueXi) UpdatePass(huo *model.HuoYuan, yid, username, newPass string) *RetryResult {
	if yid == "" || newPass == "" {
		return &RetryResult{Code: -1, Msg: "缺少上游订单ID或新密码"}
	}
	m := a.post(huo, "/api/update", map[string]string{
		"id": yid, "username": username, "pass": newPass,
	})
	if aiCode(m) != 1 {
		return &RetryResult{Code: -1, Msg: aiMsg(m)}
	}
	return &RetryResult{Code: 1, Msg: aiMsg(m)}
}

// RemoteCate 上游分类
type RemoteCate struct {
	ID   string
	Name string
}

// ListCate 获取分类 POST /api/getcate
func (a *AdapterAiXueXi) ListCate(huo *model.HuoYuan) ([]RemoteCate, error) {
	m := a.post(huo, "/api/getcate", nil)
	if aiCode(m) != 1 {
		return nil, aiErr("getcate", m)
	}
	var out []RemoteCate
	for _, obj := range aiList(m["data"]) {
		out = append(out, RemoteCate{ID: anyToStr(obj["id"]), Name: anyToStr(obj["name"])})
	}
	return out, nil
}

// ListClass 获取课程 POST /api/getclass
func (a *AdapterAiXueXi) ListClass(huo *model.HuoYuan, fenlei string) ([]RemotePlatform, error) {
	m := a.post(huo, "/api/getclass", map[string]string{"fenlei": fenlei})
	if aiCode(m) != 1 {
		return nil, aiErr("getclass(fenlei="+fenlei+")", m)
	}
	var out []RemotePlatform
	for _, obj := range aiList(m["data"]) {
		p := RemotePlatform{
			CID:     anyToStr(obj["cid"]),
			Name:    anyToStr(obj["name"]),
			Price:   anyToStr(obj["price"]),
			FenLei:  anyToStr(obj["fenlei"]),
			Content: anyToStr(obj["content"]),
		}
		if p.CID != "" || p.Name != "" {
			out = append(out, p)
		}
	}
	return out, nil
}

// ListRemotePlatforms 拉取全部商品：先取分类，再逐个分类取课程
func (a *AdapterAiXueXi) ListRemotePlatforms(huo *model.HuoYuan) ([]RemotePlatform, error) {
	if a.key(huo) == "" {
		return nil, fmt.Errorf("未配置平台 KEY（Token 或密码栏为空）")
	}
	cates, err := a.ListCate(huo)
	if err != nil {
		// 分类接口不可用时退回全量课程
		list, err2 := a.ListClass(huo, "")
		if err2 != nil {
			return nil, fmt.Errorf("%v；%v", err, err2)
		}
		return list, nil
	}
	if len(cates) == 0 {
		return a.ListClass(huo, "")
	}
	out := []RemotePlatform{}
	for _, cate := range cates {
		list, err := a.ListClass(huo, cate.ID)
		if err != nil {
			return out, err
		}
		out = append(out, list...)
	}
	return out, nil
}

// aiErr 组装易读的接口错误
func aiErr(action string, m map[string]interface{}) error {
	if aiCode(m) == -999 {
		return fmt.Errorf("%s: 返回内容不是 JSON，检查 URL 和接口路径", action)
	}
	return fmt.Errorf("%s: code=%d %s", action, aiCode(m), aiMsg(m))
}

// AccountInfo 上游账号信息
type AccountInfo struct {
	UID      string
	User     string
	Name     string
	Money    string
	AddPrice string
	Notice   string
	AddTime  string
	EndTime  string
}

// Info 查询信息 POST /api/getinfo
func (a *AdapterAiXueXi) Info(huo *model.HuoYuan) *AccountInfo {
	m := a.post(huo, "/api/getinfo", nil)
	if aiCode(m) != 1 {
		return nil
	}
	obj, _ := m["data"].(map[string]interface{})
	if obj == nil {
		return nil
	}
	return &AccountInfo{
		UID:      anyToStr(obj["uid"]),
		User:     anyToStr(obj["user"]),
		Name:     anyToStr(obj["name"]),
		Money:    anyToStr(obj["money"]),
		AddPrice: anyToStr(obj["addprice"]),
		Notice:   anyToStr(obj["notice"]),
		AddTime:  anyToStr(obj["addtime"]),
		EndTime:  anyToStr(obj["endtime"]),
	}
}

// SubmitWork 提交工单 POST /api/submitWork
func (a *AdapterAiXueXi) SubmitWork(huo *model.HuoYuan, typ, orderID, content string) (string, error) {
	m := a.post(huo, "/api/submitWork", map[string]string{
		"type": typ, "id": orderID, "content": content,
	})
	if aiCode(m) != 1 {
		return "", fmt.Errorf("%s", aiMsg(m))
	}
	return anyToStr(m["workId"]), nil
}

// QueryWork 查询工单 POST /api/queryWork
func (a *AdapterAiXueXi) QueryWork(huo *model.HuoYuan, workID string) (map[string]string, error) {
	m := a.post(huo, "/api/queryWork", map[string]string{"workId": workID})
	if aiCode(m) != 1 {
		return nil, fmt.Errorf("%s", aiMsg(m))
	}
	obj, _ := m["data"].(map[string]interface{})
	if obj == nil {
		return nil, fmt.Errorf("工单不存在")
	}
	out := map[string]string{}
	for _, k := range []string{"workId", "oid", "title", "ptname", "user", "kcname", "type", "content", "answer", "state", "addtime"} {
		out[k] = anyToStr(obj[k])
	}
	return out, nil
}

func init() {
	Register("aixuexi", &AdapterAiXueXi{})
}
