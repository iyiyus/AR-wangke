package oauth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientLoginAndCallback(t *testing.T) {
	var loginQuery, callbackQuery map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/connect.php" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		q := r.URL.Query()
		switch q.Get("act") {
		case "login":
			loginQuery = map[string]string{
				"appid": q.Get("appid"), "appkey": q.Get("appkey"),
				"type": q.Get("type"), "redirect_uri": q.Get("redirect_uri"), "state": q.Get("state"),
			}
			_ = json.NewEncoder(w).Encode(LoginResponse{Code: 0, Msg: "succ", Type: "qq", URL: "https://graph.qq.com/oauth2.0/authorize?x=1"})
		case "callback":
			callbackQuery = map[string]string{
				"appid": q.Get("appid"), "appkey": q.Get("appkey"),
				"type": q.Get("type"), "code": q.Get("code"),
			}
			_ = json.NewEncoder(w).Encode(CallbackResponse{
				Code: 0, Msg: "succ", Type: "qq", SocialUID: "u-123", Nickname: "测试用户", FaceImg: "https://a/b.png",
			})
		default:
			http.Error(w, "unexpected act", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL+"/", "app-id", "app-key", "https://site.test/api/auth/oauth/callback")

	login, err := client.Login("qq", "state-abc")
	if err != nil {
		t.Fatalf("Login error: %v", err)
	}
	if login.Code != 0 || login.URL == "" {
		t.Fatalf("unexpected login response: %+v", login)
	}
	if loginQuery["appid"] != "app-id" || loginQuery["appkey"] != "app-key" || loginQuery["type"] != "qq" {
		t.Fatalf("login params not forwarded: %+v", loginQuery)
	}
	if loginQuery["redirect_uri"] != "https://site.test/api/auth/oauth/callback" || loginQuery["state"] != "state-abc" {
		t.Fatalf("redirect_uri/state not forwarded: %+v", loginQuery)
	}

	cb, err := client.Callback("qq", "code-xyz")
	if err != nil {
		t.Fatalf("Callback error: %v", err)
	}
	if cb.SocialUID != "u-123" || cb.Nickname != "测试用户" {
		t.Fatalf("unexpected callback response: %+v", cb)
	}
	if callbackQuery["code"] != "code-xyz" || callbackQuery["type"] != "qq" {
		t.Fatalf("callback params not forwarded: %+v", callbackQuery)
	}
}

func TestClientAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>502 Bad Gateway</html>"))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "id", "key", "cb")
	if _, err := client.Login("qq", ""); err == nil {
		t.Fatal("expected error for non-json response")
	}
}
