// Package oauth 对接彩虹聚合登录（connect.php 协议）。
//
// 协议：
//
//	获取登录地址 GET {api}/connect.php?act=login&appid=&appkey=&type=&redirect_uri=&state=
//	             -> {"code":0,"msg":"succ","type":"qq","url":"https://...","qrcode":"..."}
//	回调换取资料 GET {api}/connect.php?act=callback&appid=&appkey=&type=&code=
//	             -> {"code":0,"msg":"succ","type":"qq","social_uid":"...","faceimg":"...","nickname":"..."}
//	查询用户     GET {api}/connect.php?act=query&appid=&appkey=&type=&social_uid=
package oauth

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

// Client 聚合登录客户端
type Client struct {
	endpoint string
	appID    string
	appKey   string
	callback string
	http     *http.Client
}

// NewClient 创建客户端；apiURL 可为 https://u.cccyun.cc 或带结尾斜杠的形式
func NewClient(apiURL, appID, appKey, callback string) *Client {
	base := strings.TrimRight(strings.TrimSpace(apiURL), "/")
	if !strings.HasSuffix(strings.ToLower(base), ".php") {
		base += "/connect.php"
	}
	return &Client{
		endpoint: base,
		appID:    appID,
		appKey:   appKey,
		callback: callback,
		http:     &http.Client{Timeout: 10 * time.Second},
	}
}

// LoginResponse 获取登录地址响应
type LoginResponse struct {
	Code   int    `json:"code"`
	Msg    string `json:"msg"`
	Type   string `json:"type"`
	URL    string `json:"url"`
	QRCode string `json:"qrcode"`
}

// CallbackResponse 回调响应
type CallbackResponse struct {
	Code        int    `json:"code"`
	Msg         string `json:"msg"`
	Type        string `json:"type"`
	AccessToken string `json:"access_token"`
	SocialUID   string `json:"social_uid"`
	FaceImg     string `json:"faceimg"`
	Nickname    string `json:"nickname"`
	Gender      string `json:"gender"`
	Location    string `json:"location"`
	IP          string `json:"ip"`
}

// QueryResponse 查询响应
type QueryResponse struct {
	Code        int    `json:"code"`
	Msg         string `json:"msg"`
	Type        string `json:"type"`
	SocialUID   string `json:"social_uid"`
	AccessToken string `json:"access_token"`
	Nickname    string `json:"nickname"`
	FaceImg     string `json:"faceimg"`
	Gender      string `json:"gender"`
	Location    string `json:"location"`
	IP          string `json:"ip"`
}

// Login 获取第三方登录地址
func (c *Client) Login(loginType, state string) (*LoginResponse, error) {
	params := url.Values{}
	params.Set("act", "login")
	params.Set("appid", c.appID)
	params.Set("appkey", c.appKey)
	params.Set("type", loginType)
	params.Set("redirect_uri", c.callback)
	if state != "" {
		params.Set("state", state)
	}
	body, err := c.get(params)
	if err != nil {
		return nil, err
	}
	var res LoginResponse
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, fmt.Errorf("聚合登录返回解析失败: %s", snippet(body))
	}
	return &res, nil
}

// Callback 用授权 code 换取第三方用户资料
func (c *Client) Callback(loginType, code string) (*CallbackResponse, error) {
	params := url.Values{}
	params.Set("act", "callback")
	params.Set("appid", c.appID)
	params.Set("appkey", c.appKey)
	params.Set("code", code)
	if loginType != "" {
		params.Set("type", loginType)
	}
	body, err := c.get(params)
	if err != nil {
		return nil, err
	}
	var res CallbackResponse
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, fmt.Errorf("聚合登录返回解析失败: %s", snippet(body))
	}
	if res.Type == "" {
		res.Type = loginType
	}
	return &res, nil
}

// Query 用 social_uid 查询第三方用户资料
func (c *Client) Query(loginType, socialUID string) (*QueryResponse, error) {
	params := url.Values{}
	params.Set("act", "query")
	params.Set("appid", c.appID)
	params.Set("appkey", c.appKey)
	params.Set("type", loginType)
	params.Set("social_uid", socialUID)
	body, err := c.get(params)
	if err != nil {
		return nil, err
	}
	var res QueryResponse
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, fmt.Errorf("聚合登录返回解析失败: %s", snippet(body))
	}
	return &res, nil
}

func (c *Client) get(params url.Values) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, c.endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("聚合登录接口 HTTP %d: %s", resp.StatusCode, snippet(body))
	}
	if len(body) == 0 {
		return nil, errors.New("聚合登录接口返回为空")
	}
	return body, nil
}

// NewState 生成随机 state
func NewState() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func snippet(body []byte) string {
	s := strings.TrimSpace(string(body))
	if len(s) > 120 {
		s = s[:120] + "..."
	}
	return s
}
