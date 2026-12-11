package checkorder

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"wk-go/internal/model"
)

// TestAdapterAiXueXi 校验爱学习接口的请求路径、参数与返回解析
func TestAdapterAiXueXi(t *testing.T) {
	var got map[string]map[string]string
	var getclassFenlei []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		params := map[string]string{}
		for k := range r.PostForm {
			params[k] = r.PostForm.Get(k)
		}
		if got == nil {
			got = map[string]map[string]string{}
		}
		got[r.URL.Path] = params
		if r.URL.Path == "/api/getclass" {
			getclassFenlei = append(getclassFenlei, params["fenlei"])
		}

		var resp string
		switch r.URL.Path {
		case "/api/get":
			resp = `{"code":1,"msg":"查询成功","data":[{"id":234546836,"name":"高等数学"}],"userName":"张三"}`
		case "/api/add":
			resp = `{"code":1,"msg":"提交成功","id":1001}`
		case "/api/query":
			resp = `{"code":1,"msg":"查询成功","data":[{"id":"2","kcname":"创业创新执行力","user":"19988888888","status":"进行中","process":"章节点:71/71","remarks":"80%","courseStartTime":"2023-03-15 13:37:44","examEndTime":"2023-04-01 00:00:00"}]}`
		case "/api/reset", "/api/stop", "/api/update":
			resp = `{"code":1,"msg":"操作成功"}`
		case "/api/getcate":
			resp = `{"code":1,"data":[{"id":"1","name":"学习通"},{"id":"2","name":"智慧树"}]}`
		case "/api/getclass":
			resp = `{"code":1,"data":[{"cid":"11","name":"课代表_学习通","content":"支持APP","price":1.5,"fenlei":1}]}`
		default:
			resp = `{"code":-1,"msg":"unknown"}`
		}
		_, _ = w.Write([]byte(resp))
	}))
	defer srv.Close()

	huo := &model.HuoYuan{URL: srv.URL, Token: "KEY123"}
	a := &AdapterAiXueXi{}

	q := a.Query(huo, "11", "自动识别", "19988888888", "123456")
	if q.Code != 1 || len(q.Data) != 1 || q.Data[0].ID != "234546836" || q.Data[0].Name != "高等数学" || q.UserName != "张三" {
		t.Fatalf("Query 解析异常: %+v", q)
	}
	if got["/api/get"]["platform"] != "11" || got["/api/get"]["token"] != "KEY123" {
		t.Fatalf("Query 参数异常: %+v", got["/api/get"])
	}

	add := a.Add(huo, "11", "自动识别", "19988888888", "123456", "234546836", "高等数学")
	if add.Code != 1 || add.YID != "1001" {
		t.Fatalf("Add 异常: %+v", add)
	}
	if got["/api/add"]["kcid"] != "234546836" || got["/api/add"]["kcname"] != "高等数学" {
		t.Fatalf("Add 参数异常: %+v", got["/api/add"])
	}

	items := a.Progress(huo, "19988888888")
	if len(items) != 1 || items[0].YID != "2" || items[0].StatusText != "进行中" || items[0].KCStartTime != "2023-03-15 13:37:44" || items[0].KSEndTime != "2023-04-01 00:00:00" {
		t.Fatalf("Progress 解析异常: %+v", items)
	}
	if got["/api/query"]["username"] != "19988888888" {
		t.Fatalf("Progress 参数异常: %+v", got["/api/query"])
	}

	if r := a.RetryByOrder(huo, &model.Order{YID: "2", UserAccount: "19988888888"}); r.Code != 1 {
		t.Fatalf("RetryByOrder 异常: %+v", r)
	}
	if got["/api/reset"]["id"] != "2" || got["/api/reset"]["username"] != "19988888888" {
		t.Fatalf("Retry 参数异常: %+v", got["/api/reset"])
	}

	if r := a.Stop(huo, "2", "19988888888"); r.Code != 1 {
		t.Fatalf("Stop 异常: %+v", r)
	}

	list, err := a.ListRemotePlatforms(huo)
	if err != nil || len(list) != 2 || list[0].CID != "11" {
		t.Fatalf("ListRemotePlatforms 异常: %+v %v", list, err)
	}
	if len(getclassFenlei) != 2 || getclassFenlei[0] != "1" || getclassFenlei[1] != "2" {
		t.Fatalf("getclass 未按分类请求: %+v", getclassFenlei)
	}

	// Token 为空时回退使用密码栏里的 KEY
	huoPass := &model.HuoYuan{URL: srv.URL, Pass: "PASSKEY"}
	a.Query(huoPass, "11", "自动识别", "19988888888", "123456")
	if got["/api/get"]["token"] != "PASSKEY" {
		t.Fatalf("密码栏 KEY 未生效: %+v", got["/api/get"])
	}

	// 未配置 KEY 时应明确报错而不是返回 0 条
	if _, err := a.ListRemotePlatforms(&model.HuoYuan{URL: srv.URL}); err == nil {
		t.Fatal("缺少 KEY 时未报错")
	}
}
