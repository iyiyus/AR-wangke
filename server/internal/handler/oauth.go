package handler

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
	"wk-go/internal/database"
	"wk-go/internal/middleware"
	"wk-go/internal/model"
	"wk-go/pkg/oauth"

	"github.com/gin-gonic/gin"
)

// ===== 聚合登录（彩虹聚合登录 connect.php 协议） =====

const (
	oauthStateTTL  = 10 * time.Minute
	oauthTicketTTL = 10 * time.Minute
)

// oauthPlatformNames 前端按钮展示用（后端仅做校验）
var oauthAllTypes = []string{"qq", "wx", "sina", "alipay", "douyin", "bilibili", "baidu", "huawei", "xiaomi", "dingtalk"}

type oauthStateEntry struct {
	Type     string
	Action   string // login / bind
	UID      int64
	Redirect string
	Expire   time.Time
}

var oauthStates = struct {
	sync.Mutex
	m map[string]oauthStateEntry
}{m: make(map[string]oauthStateEntry)}

type oauthTicket struct {
	Type      string
	SocialUID string
	Nickname  string
	Avatar    string
	Expire    time.Time
}

var oauthTickets = struct {
	sync.Mutex
	m map[string]oauthTicket
}{m: make(map[string]oauthTicket)}

func oauthConfigured() bool {
	return getConfigVal("login_kg") == "1" &&
		strings.TrimSpace(getConfigVal("login_apiurl")) != "" &&
		strings.TrimSpace(getConfigVal("login_appid")) != ""
}

func oauthTypes() []string {
	raw := strings.TrimSpace(getConfigVal("login_types"))
	if raw == "" {
		return []string{"qq", "wx", "sina"}
	}
	var list []string
	seen := map[string]bool{}
	for _, t := range strings.Split(raw, ",") {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || seen[t] {
			continue
		}
		for _, allow := range oauthAllTypes {
			if t == allow {
				seen[t] = true
				list = append(list, t)
				break
			}
		}
	}
	if len(list) == 0 {
		return []string{"qq", "wx", "sina"}
	}
	return list
}

func oauthTypeAllowed(t string) bool {
	for _, v := range oauthTypes() {
		if v == t {
			return true
		}
	}
	return false
}

func newOAuthClient(callback string) *oauth.Client {
	return oauth.NewClient(
		getConfigVal("login_apiurl"),
		getConfigVal("login_appid"),
		getConfigVal("login_appkey"),
		callback,
	)
}

// frontBaseURL 站点根地址（兼容反向代理）
func frontBaseURL(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	if p := c.GetHeader("X-Forwarded-Proto"); p != "" {
		scheme = strings.TrimSpace(strings.Split(p, ",")[0])
	}
	host := c.GetHeader("X-Forwarded-Host")
	if host == "" {
		host = c.Request.Host
	}
	return scheme + "://" + host
}

// safeRedirect 只允许站内路径
func safeRedirect(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") {
		return ""
	}
	return p
}

func uidFromRequest(c *gin.Context) int64 {
	auth := c.GetHeader("Authorization")
	if auth == "" {
		auth = c.Query("token")
	}
	auth = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(auth), "Bearer"))
	if auth == "" {
		return 0
	}
	claims, err := middleware.ParseToken(auth)
	if err != nil {
		return 0
	}
	return claims.UID
}

func setOAuthState(state string, entry oauthStateEntry) {
	now := time.Now()
	oauthStates.Lock()
	defer oauthStates.Unlock()
	for k, v := range oauthStates.m {
		if v.Expire.Before(now) {
			delete(oauthStates.m, k)
		}
	}
	entry.Expire = now.Add(oauthStateTTL)
	oauthStates.m[state] = entry
}

// consumeOAuthState 取出并删除 state；聚合平台未回传 state 时按 type 回退匹配最近的记录
func consumeOAuthState(state, loginType string) (oauthStateEntry, bool) {
	now := time.Now()
	oauthStates.Lock()
	defer oauthStates.Unlock()

	if state != "" {
		if entry, ok := oauthStates.m[state]; ok {
			delete(oauthStates.m, state)
			if entry.Expire.After(now) {
				return entry, true
			}
			return oauthStateEntry{}, false
		}
	}
	if loginType == "" {
		return oauthStateEntry{}, false
	}
	var (
		foundKey string
		found    oauthStateEntry
	)
	for k, v := range oauthStates.m {
		if v.Expire.Before(now) {
			delete(oauthStates.m, k)
			continue
		}
		if v.Type == loginType && v.Expire.After(found.Expire) {
			foundKey, found = k, v
		}
	}
	if foundKey != "" {
		delete(oauthStates.m, foundKey)
		return found, true
	}
	return oauthStateEntry{}, false
}

func newOAuthTicket(res *oauth.CallbackResponse) string {
	ticket := oauth.NewState()
	now := time.Now()
	oauthTickets.Lock()
	defer oauthTickets.Unlock()
	for k, v := range oauthTickets.m {
		if v.Expire.Before(now) {
			delete(oauthTickets.m, k)
		}
	}
	oauthTickets.m[ticket] = oauthTicket{
		Type:      res.Type,
		SocialUID: res.SocialUID,
		Nickname:  res.Nickname,
		Avatar:    res.FaceImg,
		Expire:    now.Add(oauthTicketTTL),
	}
	return ticket
}

func getOAuthTicket(ticket string) (oauthTicket, bool) {
	oauthTickets.Lock()
	defer oauthTickets.Unlock()
	t, ok := oauthTickets.m[ticket]
	if !ok || t.Expire.Before(time.Now()) {
		delete(oauthTickets.m, ticket)
		return oauthTicket{}, false
	}
	return t, true
}

func dropOAuthTicket(ticket string) {
	oauthTickets.Lock()
	defer oauthTickets.Unlock()
	delete(oauthTickets.m, ticket)
}

// bindOAuth 将第三方账号绑定到本地用户（同平台旧绑定会被覆盖）
func bindOAuth(uid int64, platform, socialUID, nickname, avatar string) error {
	if uid <= 0 || platform == "" || socialUID == "" {
		return errors.New("绑定信息不完整")
	}
	var other model.UserOAuth
	if err := database.DB.Where("platform = ? AND social_uid = ?", platform, socialUID).First(&other).Error; err == nil {
		if other.UID != uid {
			return errors.New("该第三方账号已被其他账号绑定")
		}
		return database.DB.Model(&other).Updates(map[string]interface{}{
			"nickname":   nickname,
			"avatar":     avatar,
			"updatetime": nowStr(),
		}).Error
	}
	var own model.UserOAuth
	if err := database.DB.Where("uid = ? AND platform = ?", uid, platform).First(&own).Error; err == nil {
		return database.DB.Model(&own).Updates(map[string]interface{}{
			"social_uid": socialUID,
			"nickname":   nickname,
			"avatar":     avatar,
			"updatetime": nowStr(),
		}).Error
	}
	return database.DB.Create(&model.UserOAuth{
		UID:        uid,
		Platform:   platform,
		SocialUID:  socialUID,
		Nickname:   nickname,
		Avatar:     avatar,
		AddTime:    nowStr(),
		UpdateTime: nowStr(),
	}).Error
}

func oauthLoginOK(c *gin.Context, user *model.User) {
	token, err := middleware.GenerateToken(user.UID, user.User)
	if err != nil {
		Fail(c, "生成token失败")
		return
	}
	database.DB.Model(user).Update("endtime", nowStr())
	OK(c, gin.H{
		"token": token,
		"user": gin.H{
			"uid":      user.UID,
			"user":     user.User,
			"name":     user.Name,
			"money":    user.Money,
			"addprice": user.AddPrice,
			"key":      user.Key,
			"yqm":      user.YQM,
			"active":   user.Active,
		},
	})
}

// GET /api/auth/oauth/config 公开的聚合登录配置
func OAuthConfig(c *gin.Context) {
	enabled := oauthConfigured()
	types := oauthTypes()
	if !enabled {
		types = []string{}
	}
	OK(c, gin.H{"enabled": enabled, "types": types})
}

// GET /api/auth/oauth/login 获取第三方登录地址
func OAuthLogin(c *gin.Context) {
	if !oauthConfigured() {
		Fail(c, "聚合登录未开启")
		return
	}
	loginType := strings.ToLower(strings.TrimSpace(c.Query("type")))
	if loginType == "" {
		Fail(c, "请指定登录方式")
		return
	}
	if !oauthTypeAllowed(loginType) {
		Fail(c, "不支持的登录方式")
		return
	}

	action := strings.ToLower(strings.TrimSpace(c.Query("action")))
	uid := int64(0)
	if action == "bind" {
		uid = uidFromRequest(c)
		if uid <= 0 {
			Fail(c, "请先登录后再绑定")
			return
		}
	} else {
		action = "login"
	}

	state := oauth.NewState()
	setOAuthState(state, oauthStateEntry{
		Type:     loginType,
		Action:   action,
		UID:      uid,
		Redirect: safeRedirect(c.Query("redirect")),
	})

	client := newOAuthClient(frontBaseURL(c) + "/api/auth/oauth/callback")
	res, err := client.Login(loginType, state)
	if err != nil {
		Fail(c, "获取登录地址失败: "+err.Error())
		return
	}
	if res.Code != 0 || res.URL == "" {
		msg := res.Msg
		if msg == "" {
			msg = "聚合登录返回异常"
		}
		Fail(c, msg)
		return
	}
	OK(c, gin.H{"url": res.URL, "qrcode": res.QRCode, "state": state})
}

// GET /api/auth/oauth/callback 第三方回调（浏览器跳转）
func OAuthCallback(c *gin.Context) {
	front := frontBaseURL(c)
	if !oauthConfigured() {
		c.Redirect(302, front+"/#/auth/login?oauth_error="+url.QueryEscape("聚合登录未开启"))
		return
	}

	code := strings.TrimSpace(c.Query("code"))
	loginType := strings.ToLower(strings.TrimSpace(c.Query("type")))
	state := strings.TrimSpace(c.Query("state"))
	if code == "" {
		c.Redirect(302, front+"/#/auth/login?oauth_error="+url.QueryEscape("授权失败，请重试"))
		return
	}

	entry, hasState := consumeOAuthState(state, loginType)
	if entry.Type != "" {
		loginType = entry.Type
	}

	client := newOAuthClient(front + "/api/auth/oauth/callback")
	res, err := client.Callback(loginType, code)
	if err != nil {
		c.Redirect(302, front+"/#/auth/login?oauth_error="+url.QueryEscape(err.Error()))
		return
	}
	if res.Code != 0 || res.SocialUID == "" {
		msg := res.Msg
		if msg == "" {
			msg = "授权失败，请重试"
		}
		c.Redirect(302, front+"/#/auth/login?oauth_error="+url.QueryEscape(msg))
		return
	}

	// 场景一：已登录用户主动绑定
	if hasState && entry.Action == "bind" && entry.UID > 0 {
		target := "/system/user-center"
		if entry.Redirect != "" {
			target = entry.Redirect
		}
		if err := bindOAuth(entry.UID, res.Type, res.SocialUID, res.Nickname, res.FaceImg); err != nil {
			c.Redirect(302, front+"/#"+target+"?oauth_error="+url.QueryEscape(err.Error()))
			return
		}
		c.Redirect(302, front+"/#"+target+"?oauth=bind_success")
		return
	}

	// 场景二：已绑定过该第三方账号，直接登录
	var binding model.UserOAuth
	if err := database.DB.Where("platform = ? AND social_uid = ?", res.Type, res.SocialUID).First(&binding).Error; err == nil {
		var user model.User
		if err := database.DB.First(&user, binding.UID).Error; err != nil {
			c.Redirect(302, front+"/#/auth/login?oauth_error="+url.QueryEscape("绑定的账号不存在"))
			return
		}
		if user.Active == "0" {
			c.Redirect(302, front+"/#/auth/login?oauth_error="+url.QueryEscape("账号已被封禁"))
			return
		}
		token, err := middleware.GenerateToken(user.UID, user.User)
		if err != nil {
			c.Redirect(302, front+"/#/auth/login?oauth_error="+url.QueryEscape("生成登录凭证失败"))
			return
		}
		database.DB.Model(&user).Update("endtime", nowStr())
		target := "/"
		if entry.Redirect != "" {
			target = entry.Redirect
		}
		c.Redirect(302, front+"/#/auth/oauth-success?token="+url.QueryEscape(token)+"&redirect="+url.QueryEscape(target))
		return
	}

	// 场景三：首次登录，跳转绑定页（用一次性 ticket 防止参数伪造）
	ticket := newOAuthTicket(res)
	params := url.Values{}
	params.Set("ticket", ticket)
	params.Set("type", res.Type)
	if res.Nickname != "" {
		params.Set("nickname", res.Nickname)
	}
	if res.FaceImg != "" {
		params.Set("avatar", res.FaceImg)
	}
	c.Redirect(302, front+"/#/auth/oauth-bind?"+params.Encode())
}

// GET /api/user/oauth/status 当前用户绑定状态
func OAuthBindStatus(c *gin.Context) {
	uid, _ := c.Get("uid")
	var list []model.UserOAuth
	database.DB.Where("uid = ?", uid).Order("id ASC").Find(&list)
	bindings := make(map[string]gin.H, len(list))
	for _, b := range list {
		bindings[b.Platform] = gin.H{"nickname": b.Nickname, "avatar": b.Avatar}
	}
	OK(c, gin.H{
		"enabled":  oauthConfigured(),
		"types":    oauthTypes(),
		"bindings": bindings,
	})
}

// POST /api/user/oauth/bind 绑定（前端拿到 code 后直接提交）
func OAuthBind(c *gin.Context) {
	if !oauthConfigured() {
		Fail(c, "聚合登录未开启")
		return
	}
	var req struct {
		Code string `json:"code" binding:"required"`
		Type string `json:"type"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, "参数错误")
		return
	}
	uidVal, _ := c.Get("uid")
	uid, _ := uidVal.(int64)
	client := newOAuthClient(frontBaseURL(c) + "/api/auth/oauth/callback")
	res, err := client.Callback(strings.ToLower(strings.TrimSpace(req.Type)), req.Code)
	if err != nil {
		Fail(c, err.Error())
		return
	}
	if res.Code != 0 || res.SocialUID == "" {
		Fail(c, "授权失败，请重试")
		return
	}
	if err := bindOAuth(uid, res.Type, res.SocialUID, res.Nickname, res.FaceImg); err != nil {
		Fail(c, err.Error())
		return
	}
	OK(c, gin.H{"platform": res.Type, "nickname": res.Nickname})
}

// POST /api/user/oauth/unbind 解绑
func OAuthUnbind(c *gin.Context) {
	var req struct {
		Platform string `json:"platform"`
	}
	_ = c.ShouldBindJSON(&req)
	platform := strings.ToLower(strings.TrimSpace(req.Platform))
	if platform == "" {
		platform = strings.ToLower(strings.TrimSpace(c.Param("platform")))
	}
	if platform == "" {
		Fail(c, "请指定要解绑的平台")
		return
	}
	uid, _ := c.Get("uid")
	if err := database.DB.Where("uid = ? AND platform = ?", uid, platform).Delete(&model.UserOAuth{}).Error; err != nil {
		Fail(c, "解绑失败")
		return
	}
	OK(c, nil)
}

// POST /api/auth/oauth/login-bind 已有账号登录并绑定
func OAuthLoginBind(c *gin.Context) {
	var req struct {
		Ticket  string `json:"ticket" binding:"required"`
		Account string `json:"account" binding:"required"`
		Pass    string `json:"pass" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, "参数错误")
		return
	}
	t, ok := getOAuthTicket(req.Ticket)
	if !ok {
		Fail(c, "授权已过期，请重新登录")
		return
	}

	var user model.User
	if err := database.DB.Where("user = ? AND pass = ?", req.Account, req.Pass).First(&user).Error; err != nil {
		Fail(c, "账号或密码错误")
		return
	}
	if user.Active == "0" {
		Fail(c, "账号已被封禁")
		return
	}
	if err := bindOAuth(user.UID, t.Type, t.SocialUID, t.Nickname, t.Avatar); err != nil {
		Fail(c, err.Error())
		return
	}
	dropOAuthTicket(req.Ticket)
	oauthLoginOK(c, &user)
}

// POST /api/auth/oauth/register-bind 注册新账号并绑定
func OAuthRegisterBind(c *gin.Context) {
	var req struct {
		Ticket  string `json:"ticket" binding:"required"`
		Name    string `json:"name"`
		Account string `json:"account" binding:"required"`
		Pass    string `json:"pass" binding:"required"`
		YQM     string `json:"yqm"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, "参数错误")
		return
	}
	t, ok := getOAuthTicket(req.Ticket)
	if !ok {
		Fail(c, "授权已过期，请重新登录")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = t.Nickname
	}
	if name == "" {
		name = req.Account
	}
	user, msg := createUserWithInvite(name, req.Account, req.Pass, strings.TrimSpace(req.YQM), "", c.ClientIP())
	if msg != "" {
		Fail(c, msg)
		return
	}
	if t.Avatar != "" && user.FaceImg == "" {
		database.DB.Model(user).Update("faceimg", t.Avatar)
		user.FaceImg = t.Avatar
	}
	if t.Nickname != "" && user.Nickname == "" {
		database.DB.Model(user).Update("nickname", t.Nickname)
		user.Nickname = t.Nickname
	}
	if err := bindOAuth(user.UID, t.Type, t.SocialUID, t.Nickname, t.Avatar); err != nil {
		Fail(c, fmt.Sprintf("账号已创建，但绑定失败: %v", err))
		return
	}
	dropOAuthTicket(req.Ticket)
	oauthLoginOK(c, user)
}
