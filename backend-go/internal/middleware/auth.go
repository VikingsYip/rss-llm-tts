package middleware

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const AuthCookieName = "rss_auth"

var (
	authSecretOnce sync.Once
	authSecret     []byte
)

// AuthSecret 返回会话签名密钥，优先读 AUTH_SECRET 环境变量，否则生成随机密钥
func AuthSecret() []byte {
	authSecretOnce.Do(func() {
		s := strings.TrimSpace(os.Getenv("AUTH_SECRET"))
		if s == "" {
			b := make([]byte, 32)
			if _, err := rand.Read(b); err != nil {
				panic(err)
			}
			s = base64.RawURLEncoding.EncodeToString(b)
		}
		authSecret = []byte(s)
	})
	return authSecret
}

type authClaims struct {
	Username string `json:"u"`
	Exp      int64  `json:"exp"`
}

// SignToken 签发 HMAC-SHA256 签名的会话令牌
func SignToken(username string, ttl time.Duration) (string, error) {
	claims, err := json.Marshal(authClaims{
		Username: username,
		Exp:      time.Now().Add(ttl).Unix(),
	})
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(claims)
	mac := hmac.New(sha256.New, AuthSecret())
	mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payload + "." + sig, nil
}

// VerifyToken 校验会话令牌并返回用户名
func VerifyToken(token string) (string, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", false
	}
	mac := hmac.New(sha256.New, AuthSecret())
	mac.Write([]byte(parts[0]))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[1]), []byte(expected)) {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", false
	}
	var claims authClaims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return "", false
	}
	if claims.Username == "" || claims.Exp < time.Now().Unix() {
		return "", false
	}
	return claims.Username, true
}

func tokenFromRequest(c *gin.Context) string {
	if t, err := c.Cookie(AuthCookieName); err == nil && t != "" {
		return t
	}
	h := c.GetHeader("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

// CurrentUser 返回当前请求已认证的用户名
func CurrentUser(c *gin.Context) (string, bool) {
	return VerifyToken(tokenFromRequest(c))
}

// AuthRequired 保护业务 API，未登录返回 401 JSON
func AuthRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, ok := CurrentUser(c); !ok {
			c.JSON(401, gin.H{"success": false, "message": "未登录或登录已过期，请重新登录"})
			c.Abort()
			return
		}
		c.Next()
	}
}

// VerifyEndpoint 供 nginx auth_request 内部调用，仅返回 200/401
func VerifyEndpoint() gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, ok := CurrentUser(c); !ok {
			c.Status(401)
			c.Abort()
			return
		}
		c.Status(200)
		c.Abort()
	}
}
