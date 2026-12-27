package handlers

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/raciel/rss-llm-tts/internal/middleware"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const (
	captchaChars      = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	captchaTTL        = 5 * time.Minute
	sessionTTL        = 7 * 24 * time.Hour
	maxLoginFailures  = 5
	loginLockDuration = 5 * time.Minute
)

type captchaItem struct {
	Code      string
	ExpiresAt time.Time
}

type loginAttempt struct {
	Failures    int
	LockedUntil time.Time
}

type authUser struct {
	ID           uint       `gorm:"primaryKey"`
	Username     string     `gorm:"column:username;size:50;uniqueIndex;not null"`
	PasswordHash string     `gorm:"column:password_hash;size:255;not null"`
	Role         string     `gorm:"column:role;size:20"`
	CreatedAt    *time.Time `gorm:"column:created_at"`
}

func (authUser) TableName() string { return "users" }

// AuthHandler 处理验证码、登录、登出与 nginx auth_request 校验
type AuthHandler struct {
	db       *gorm.DB
	mu       sync.Mutex
	captchas map[string]captchaItem
	attempts map[string]loginAttempt
}

func NewAuthHandler(db *gorm.DB) *AuthHandler {
	h := &AuthHandler{
		db:       db,
		captchas: make(map[string]captchaItem),
		attempts: make(map[string]loginAttempt),
	}
	go h.cleanupLoop()
	return h
}

func (h *AuthHandler) cleanupLoop() {
	ticker := time.NewTicker(2 * time.Minute)
	defer ticker.Stop()
	for now := range ticker.C {
		h.mu.Lock()
		for id, item := range h.captchas {
			if now.After(item.ExpiresAt) {
				delete(h.captchas, id)
			}
		}
		for ip, att := range h.attempts {
			if !att.LockedUntil.IsZero() && now.After(att.LockedUntil) && att.Failures >= maxLoginFailures {
				delete(h.attempts, ip)
			}
		}
		h.mu.Unlock()
	}
}

func randomInt(max int) (int, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0, err
	}
	return int(n.Int64()), nil
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func generateCaptcha() (id, code, svg string, err error) {
	chars := make([]byte, 4)
	for i := range chars {
		idx, err := randomInt(len(captchaChars))
		if err != nil {
			return "", "", "", err
		}
		chars[i] = captchaChars[idx]
	}
	code = string(chars)

	var sb strings.Builder
	sb.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="132" height="42" viewBox="0 0 132 42">`)
	sb.WriteString(`<rect width="132" height="42" rx="4" fill="#f1f5f9"/>`)
	colors := []string{"#1d4ed8", "#b91c1c", "#047857", "#7c3aed", "#c2410c", "#0f172a"}

	for i := 0; i < 4; i++ {
		x1, _ := randomInt(132)
		y1, _ := randomInt(42)
		x2, _ := randomInt(132)
		y2, _ := randomInt(42)
		ci, _ := randomInt(len(colors))
		sb.WriteString(fmt.Sprintf(`<line x1="%d" y1="%d" x2="%d" y2="%d" stroke="%s" stroke-opacity="0.35" stroke-width="1.2"/>`, x1, y1, x2, y2, colors[ci]))
	}
	for i, ch := range code {
		x := 20 + i*28
		angle, _ := randomInt(35)
		angle -= 17
		ci, _ := randomInt(len(colors))
		sb.WriteString(fmt.Sprintf(`<text x="%d" y="30" font-family="Arial,Helvetica,sans-serif" font-size="25" font-weight="bold" fill="%s" transform="rotate(%d %d 24)">%c</text>`, x, colors[ci], angle, x, ch))
	}
	for i := 0; i < 24; i++ {
		x, _ := randomInt(132)
		y, _ := randomInt(42)
		sb.WriteString(fmt.Sprintf(`<circle cx="%d" cy="%d" r="1" fill="#64748b" fill-opacity="0.5"/>`, x, y))
	}
	sb.WriteString(`</svg>`)

	id, err = randomHex(16)
	if err != nil {
		return "", "", "", err
	}
	svg = "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(sb.String()))
	return id, code, svg, nil
}

// Captcha GET /api/auth/captcha
func (h *AuthHandler) Captcha(c *gin.Context) {
	id, code, svg, err := generateCaptcha()
	if err != nil {
		Error(c, 500, "验证码生成失败")
		return
	}
	h.mu.Lock()
	h.captchas[id] = captchaItem{Code: code, ExpiresAt: time.Now().Add(captchaTTL)}
	h.mu.Unlock()
	Success(c, gin.H{"captchaId": id, "image": svg, "expiresIn": int(captchaTTL.Seconds())})
}

func (h *AuthHandler) recordFailure(ip string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	att := h.attempts[ip]
	att.Failures++
	if att.Failures >= maxLoginFailures {
		att.LockedUntil = time.Now().Add(loginLockDuration)
		att.Failures = 0
	}
	h.attempts[ip] = att
}

// Login POST /api/auth/login
func (h *AuthHandler) Login(c *gin.Context) {
	var req struct {
		Username  string `json:"username"`
		Password  string `json:"password"`
		CaptchaID string `json:"captchaId"`
		Captcha   string `json:"captcha"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, 400, "请求参数错误")
		return
	}
	ip := c.ClientIP()
	h.mu.Lock()
	if att, ok := h.attempts[ip]; ok && time.Now().Before(att.LockedUntil) {
		remain := int(time.Until(att.LockedUntil).Seconds()) + 1
		h.mu.Unlock()
		Error(c, 429, fmt.Sprintf("登录失败次数过多，请 %d 秒后再试", remain))
		return
	}
	item, ok := h.captchas[req.CaptchaID]
	delete(h.captchas, req.CaptchaID)
	h.mu.Unlock()

	if !ok || time.Now().After(item.ExpiresAt) || !strings.EqualFold(strings.TrimSpace(req.Captcha), item.Code) {
		h.recordFailure(ip)
		Error(c, 400, "验证码错误或已过期")
		return
	}

	var u authUser
	if err := h.db.Where("username = ?", strings.TrimSpace(req.Username)).First(&u).Error; err != nil {
		h.recordFailure(ip)
		Error(c, 401, "账号或密码错误")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)); err != nil {
		h.recordFailure(ip)
		Error(c, 401, "账号或密码错误")
		return
	}

	h.mu.Lock()
	delete(h.attempts, ip)
	h.mu.Unlock()

	token, err := middleware.SignToken(u.Username, sessionTTL)
	if err != nil {
		Error(c, 500, "登录令牌签发失败")
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(middleware.AuthCookieName, token, int(sessionTTL.Seconds()), "/", "", false, true)
	Success(c, gin.H{"username": u.Username, "role": u.Role})
}

// Logout POST /api/auth/logout
func (h *AuthHandler) Logout(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(middleware.AuthCookieName, "", -1, "/", "", false, true)
	Success(c, gin.H{"message": "已退出登录"})
}

// Me GET /api/auth/me
func (h *AuthHandler) Me(c *gin.Context) {
	username, ok := middleware.CurrentUser(c)
	if !ok {
		Success(c, gin.H{"authenticated": false})
		return
	}
	Success(c, gin.H{"authenticated": true, "username": username})
}

// Verify GET /auth/verify 供 nginx auth_request 内部调用
func (h *AuthHandler) Verify(c *gin.Context) {
	middleware.VerifyEndpoint()(c)
}

// EnsureUser 若指定账号不存在则创建（从 AUTH_USER / AUTH_PASSWORD 环境变量初始化）
func (h *AuthHandler) EnsureUser(username, password string) error {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return nil
	}
	var count int64
	if err := h.db.Model(&authUser{}).Where("username = ?", username).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return h.db.Create(&authUser{
		Username:     username,
		PasswordHash: string(hash),
		Role:         "admin",
	}).Error
}
