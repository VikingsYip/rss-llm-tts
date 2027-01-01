package handlers

import (
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/raciel/rss-llm-tts/internal/models"
	"github.com/raciel/rss-llm-tts/internal/services"
	"gorm.io/gorm"
)

// OpenAPIHandler 开放 API 处理器（免登录，供其他 Agent 调用）
type OpenAPIHandler struct {
	db *gorm.DB
}

func NewOpenAPIHandler(db *gorm.DB) *OpenAPIHandler {
	return &OpenAPIHandler{db: db}
}

// agentName 读取调用方自报名称：X-Agent-Name 头 → ?agent= 查询参数 → "anonymous"
func agentName(c *gin.Context) string {
	name := strings.TrimSpace(c.GetHeader("X-Agent-Name"))
	if name == "" {
		name = strings.TrimSpace(c.Query("agent"))
	}
	if name == "" {
		name = "anonymous"
	}
	if len(name) > 190 {
		name = name[:190]
	}
	return name
}

// clientIP 取真实调用方 IP（nginx 反代场景下 X-Forwarded-For 首个）
func clientIP(c *gin.Context) string {
	xff := c.GetHeader("X-Forwarded-For")
	if xff != "" {
		parts := strings.Split(xff, ",")
		ip := strings.TrimSpace(parts[0])
		if ip != "" {
			return ip
		}
	}
	if host, _, err := net.SplitHostPort(c.Request.RemoteAddr); err == nil {
		return host
	}
	return c.Request.RemoteAddr
}

// logCall 异步写入调用日志（失败不影响响应）
func (h *OpenAPIHandler) logCall(c *gin.Context, status int) {
	entry := models.OpenAPICallLog{
		AgentName: agentName(c),
		IP:        clientIP(c),
		Endpoint:  c.Request.URL.Path,
		Method:    c.Request.Method,
		Status:    status,
	}
	go func() {
		// 独立短超时写入，避免影响主请求
		_ = h.db.Create(&entry).Error
	}()
}

// Overview GET /open/v1/overview — 数据源概览
func (h *OpenAPIHandler) Overview(c *gin.Context) {
	var total int64
	var withContent int64
	var lastPushedAt *time.Time
	h.db.Model(&models.JiafangPushLog{}).Count(&total)
	h.db.Model(&models.JiafangPushLog{}).Where("content <> ''").Count(&withContent)
	h.db.Model(&models.JiafangPushLog{}).Select("MAX(pushedAt)").Scan(&lastPushedAt)

	forms := make([]gin.H, 0)
	type formRow struct {
		Form string
		Cnt  int64
	}
	var rows []formRow
	h.db.Model(&models.JiafangPushLog{}).Select("form, COUNT(*) as cnt").Group("form").Scan(&rows)
	for _, r := range rows {
		forms = append(forms, gin.H{"form": r.Form, "count": r.Cnt})
	}

	h.logCall(c, 200)
	c.JSON(200, gin.H{
		"success":       true,
		"api":           "jiafang-open-api",
		"version":       "1.0",
		"articlesTotal": total,
		"articlesWithContent": withContent,
		"lastPushedAt":  lastPushedAt,
		"forms":         forms,
		"endpoints": []string{
			"GET /open/v1/overview",
			"GET /open/v1/articles?limit=50&form=对话稿",
			"GET /open/v1/articles/{id}",
			"GET /open/v1/search?q=关键词&limit=20",
			"GET /open/v1/stats/calls?days=7",
		},
	})
}

// ListArticles GET /open/v1/articles — 文章列表（不含正文，附 hasContent 标记）
func (h *OpenAPIHandler) ListArticles(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if offset < 0 {
		offset = 0
	}
	form := strings.TrimSpace(c.Query("form"))

	query := h.db.Model(&models.JiafangPushLog{})
	if form != "" {
		query = query.Where("form = ?", form)
	}
	var total int64
	query.Count(&total)

	logs := make([]models.JiafangPushLog, 0, limit)
	dbq := query.Order("pushedAt DESC").Limit(limit).Offset(offset)
	if err := dbq.Find(&logs).Error; err != nil {
		h.logCall(c, 500)
		c.JSON(500, gin.H{"success": false, "error": err.Error()})
		return
	}

	items := make([]gin.H, 0, len(logs))
	for _, l := range logs {
		items = append(items, gin.H{
			"id":         l.ID,
			"title":      l.Title,
			"sourceTitle": l.SourceTitle,
			"digest":     l.Digest,
			"form":       l.Form,
			"pushedAt":   l.PushedAt,
			"hasContent": l.Content != "",
			"contentLength": len(l.Content),
			"url":        fmt.Sprintf("/open/v1/articles/%d", l.ID),
		})
	}
	h.logCall(c, 200)
	c.JSON(200, gin.H{
		"success": true,
		"total":   total,
		"count":   len(items),
		"limit":   limit,
		"offset":  offset,
		"articles": items,
	})
}

// GetArticle GET /open/v1/articles/:id — 单篇文章（含完整正文 HTML）
func (h *OpenAPIHandler) GetArticle(c *gin.Context) {
	var id uint
	if _, err := fmt.Sscanf(c.Param("id"), "%d", &id); err != nil {
		h.logCall(c, 400)
		c.JSON(400, gin.H{"success": false, "error": "无效的文章ID"})
		return
	}
	var entry models.JiafangPushLog
	if err := h.db.First(&entry, id).Error; err != nil {
		h.logCall(c, 404)
		c.JSON(404, gin.H{"success": false, "error": "文章不存在"})
		return
	}
	if strings.TrimSpace(c.Query("format")) == "markdown" {
		h.logCall(c, 200)
		c.JSON(200, gin.H{
			"success": true,
			"format":  "markdown",
			"article": gin.H{
				"id":         entry.ID,
				"title":      entry.Title,
				"sourceTitle": entry.SourceTitle,
				"digest":     entry.Digest,
				"form":       entry.Form,
				"pushedAt":   entry.PushedAt,
				"mediaId":    entry.MediaID,
				"content":    htmlToMarkdown(entry.Content),
			},
		})
		return
	}
	h.logCall(c, 200)
	c.JSON(200, gin.H{
		"success": true,
		"article": gin.H{
			"id":         entry.ID,
			"title":      entry.Title,
			"sourceTitle": entry.SourceTitle,
			"digest":     entry.Digest,
			"form":       entry.Form,
			"pushedAt":   entry.PushedAt,
			"mediaId":    entry.MediaID,
			"content":    entry.Content,
		},
	})
}

// Search GET /open/v1/search?q=关键词 — 标题/摘要/正文检索
func (h *OpenAPIHandler) Search(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	if q == "" {
		h.logCall(c, 400)
		c.JSON(400, gin.H{"success": false, "error": "缺少参数 q"})
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	keyword := "%" + q + "%"
	logs := make([]models.JiafangPushLog, 0, limit)
	if err := h.db.Where("title LIKE ? OR digest LIKE ? OR content LIKE ?", keyword, keyword, keyword).
		Order("pushedAt DESC").Limit(limit).Find(&logs).Error; err != nil {
		h.logCall(c, 500)
		c.JSON(500, gin.H{"success": false, "error": err.Error()})
		return
	}
	items := make([]gin.H, 0, len(logs))
	for _, l := range logs {
		snippet := l.Digest
		if snippet == "" && l.Content != "" {
			plain := stripHTMLTags(l.Content)
			if idx := strings.Index(plain, q); idx >= 0 {
				start := idx - 30
				if start < 0 {
					start = 0
				}
				end := idx + len(q) + 80
				if end > len(plain) {
					end = len(plain)
				}
				snippet = "…" + plain[start:end] + "…"
			} else if len(plain) > 120 {
				snippet = plain[:120] + "…"
			}
		}
		items = append(items, gin.H{
			"id":       l.ID,
			"title":    l.Title,
			"form":     l.Form,
			"pushedAt": l.PushedAt,
			"snippet":  snippet,
			"url":      fmt.Sprintf("/open/v1/articles/%d", l.ID),
		})
	}
	h.logCall(c, 200)
	c.JSON(200, gin.H{
		"success": true,
		"query":   q,
		"count":   len(items),
		"results": items,
	})
}

// CallStats GET /open/v1/stats/calls?days=7 — 调用统计（按 Agent / 按 IP / 按日）
func (h *OpenAPIHandler) CallStats(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "7"))
	if days <= 0 || days > 90 {
		days = 7
	}
	since := time.Now().AddDate(0, 0, -days)

	var total int64
	h.db.Model(&models.OpenAPICallLog{}).Where("createdAt >= ?", since).Count(&total)

	type byAgent struct {
		AgentName string    `gorm:"column:agentName" json:"agentName"`
		Calls     int64     `gorm:"column:calls" json:"calls"`
		LastIP    string    `gorm:"column:lastIP" json:"lastIP"`
		LastCall  time.Time `gorm:"column:lastCall" json:"lastCall"`
	}
	// 前端展示时由 handler 补充国家字段（lastCountry）
	agents := make([]byAgent, 0)
	h.db.Model(&models.OpenAPICallLog{}).
		Select("agentName, COUNT(*) as calls, MAX(ip) as lastIP, MAX(createdAt) as lastCall").
		Where("createdAt >= ?", since).Group("agentName").Order("calls DESC").Scan(&agents)

	type byIP struct {
		IP       string    `gorm:"column:ip" json:"ip"`
		Calls    int64     `gorm:"column:calls" json:"calls"`
		LastCall time.Time `gorm:"column:lastCall" json:"lastCall"`
	}
	ips := make([]byIP, 0)
	h.db.Model(&models.OpenAPICallLog{}).
		Select("ip, COUNT(*) as calls, MAX(createdAt) as lastCall").
		Where("createdAt >= ?", since).Group("ip").Order("calls DESC").Scan(&ips)

	type byDay struct {
		Day   string `gorm:"column:day" json:"day"`
		Calls int64  `gorm:"column:calls" json:"calls"`
	}
	days2 := make([]byDay, 0)
	h.db.Model(&models.OpenAPICallLog{}).
		Select("DATE_FORMAT(createdAt, '%Y-%m-%d') as day, COUNT(*) as calls").
		Where("createdAt >= ?", since).Group("day").Order("day DESC").Scan(&days2)

	recent := make([]models.OpenAPICallLog, 0, 50)
	h.db.Where("createdAt >= ?", since).Order("createdAt DESC").Limit(50).Find(&recent)

	// 为 Agent/IP 统计补充国家归属
	agentItems := make([]gin.H, 0, len(agents))
	for _, a := range agents {
		iso, country := services.CountryByIP(a.LastIP)
		agentItems = append(agentItems, gin.H{
			"agentName":   a.AgentName,
			"calls":       a.Calls,
			"lastIP":      a.LastIP,
			"lastCountry": country,
			"lastCountryIso": iso,
			"lastCall":    a.LastCall,
		})
	}
	ipItems := make([]gin.H, 0, len(ips))
	for _, i := range ips {
		iso, country := services.CountryByIP(i.IP)
		ipItems = append(ipItems, gin.H{
			"ip":          i.IP,
			"calls":       i.Calls,
			"country":     country,
			"countryIso":  iso,
			"lastCall":    i.LastCall,
		})
	}

	h.logCall(c, 200)
	c.JSON(200, gin.H{
		"success":    true,
		"days":       days,
		"totalCalls": total,
		"byAgent":    agentItems,
		"byIP":       ipItems,
		"byDay":      days2,
		"recent":     recent,
	})
}

// OpenAPISpec GET /open/v1/openapi.json — 机器可读的 OpenAPI 3.0 规范（供 Agent 自动发现接入）
func (h *OpenAPIHandler) OpenAPISpec(c *gin.Context) {
	base := "http://" + c.Request.Host + "/open/v1"
	spec := fmt.Sprintf(`{
  "openapi": "3.0.3",
  "info": {
    "title": "甲方视觉开放 API (jiafang-open-api)",
    "description": "微信公众号「甲方视觉」已发布文章数据源：甲方/乙方视角的 AI 商业观察（公众号长文、对话稿、单人口播）。无需鉴权。请调用方在请求头 X-Agent-Name 自报 Agent 名称（或加 ?agent= 参数），用于调用统计。每次调用会记录 IP、时间、Agent 名称。内容版权归原作者，使用请注明来源「甲方视觉」公众号。",
    "version": "1.0.0"
  },
  "servers": [{"url": "https://rss.bottledream.ml/open/v1"}, {"url": "%s"}],
  "tags": [
    {"name": "articles", "description": "已推送文章"},
    {"name": "stats", "description": "调用统计"}
  ],
  "paths": {
    "/overview": {
      "get": {
        "tags": ["articles"],
        "summary": "数据源概览：文章总数、形态分布、最近更新时间、端点清单",
        "parameters": [{"$ref": "#/components/parameters/AgentName"}],
        "responses": {"200": {"description": "OK"}}
      }
    },
    "/articles": {
      "get": {
        "tags": ["articles"],
        "summary": "文章列表（不含正文，按推送时间倒序，分页）",
        "parameters": [
          {"$ref": "#/components/parameters/AgentName"},
          {"name": "limit", "in": "query", "schema": {"type": "integer", "default": 50, "maximum": 200}, "description": "每页条数"},
          {"name": "offset", "in": "query", "schema": {"type": "integer", "default": 0}, "description": "偏移量"},
          {"name": "form", "in": "query", "schema": {"type": "string", "enum": ["公众号长文", "对话稿", "单人口播"]}, "description": "按形态过滤"}
        ],
        "responses": {"200": {"description": "OK"}}
      }
    },
    "/articles/{id}": {
      "get": {
        "tags": ["articles"],
        "summary": "单篇文章详情，含完整正文（默认 HTML；format=markdown 返回 Markdown，图片用 ![](url) 语法）",
        "parameters": [
          {"$ref": "#/components/parameters/AgentName"},
          {"name": "id", "in": "path", "required": true, "schema": {"type": "integer"}},
          {"name": "format", "in": "query", "schema": {"type": "string", "enum": ["html", "markdown"], "default": "html"}, "description": "正文格式：markdown 时图片输出为 ![](url)，Agent/渲染器兼容性更好"}
        ],
        "responses": {"200": {"description": "OK"}, "404": {"description": "文章不存在"}}
      }
    },
    "/search": {
      "get": {
        "tags": ["articles"],
        "summary": "全文检索（标题/摘要/正文）",
        "parameters": [
          {"$ref": "#/components/parameters/AgentName"},
          {"name": "q", "in": "query", "required": true, "schema": {"type": "string"}, "description": "关键词"},
          {"name": "limit", "in": "query", "schema": {"type": "integer", "default": 20, "maximum": 100}}
        ],
        "responses": {"200": {"description": "OK"}, "400": {"description": "缺少参数 q"}}
      }
    },
    "/stats/calls": {
      "get": {
        "tags": ["stats"],
        "summary": "API 调用统计（按 Agent / 按 IP / 按天聚合 + 最近调用记录）",
        "parameters": [
          {"$ref": "#/components/parameters/AgentName"},
          {"name": "days", "in": "query", "schema": {"type": "integer", "default": 7, "maximum": 90}, "description": "统计窗口（天）"}
        ],
        "responses": {"200": {"description": "OK"}}
      }
    },
    "/openapi.json": {
      "get": {
        "tags": ["stats"],
        "summary": "本规范文件",
        "responses": {"200": {"description": "OK"}}
      }
    }
  },
  "components": {
    "parameters": {
      "AgentName": {
        "name": "X-Agent-Name", "in": "header",
        "schema": {"type": "string"},
        "description": "调用方自报的 Agent 名称，用于调用统计（缺省记为 anonymous）"
      }
    }
  }
}`, base)
	h.logCall(c, 200)
	c.Data(200, "application/json; charset=utf-8", []byte(spec))
}

// stripHTMLTags 去除 HTML 标签用于生成纯文本摘要
func stripHTMLTags(s string) string {
	var b strings.Builder
	inTag := false
	for _, r := range s {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
		case !inTag:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// htmlToMarkdown 将公众号正文 HTML 转换为 Markdown（图片用 ![alt](url) 语法）
func htmlToMarkdown(htmlStr string) string {
	s := htmlStr
	// <img src="..." alt="..."> → ![alt](src)
	s = regexp.MustCompile(`<img[^>]*src="([^"]+)"[^>]*>`).ReplaceAllStringFunc(s, func(m string) string {
		src := regexp.MustCompile(`src="([^"]+)"`).FindStringSubmatch(m)
		alt := regexp.MustCompile(`alt="([^"]*)"`).FindStringSubmatch(m)
		if len(src) < 2 {
			return m
		}
		altText := ""
		if len(alt) >= 2 {
			altText = alt[1]
		}
		return fmt.Sprintf("![%s](%s)", altText, src[1])
	})
	// 标题
	s = regexp.MustCompile(`(?i)<h1[^>]*>(.*?)</h1>`).ReplaceAllString(s, "# $1\n\n")
	s = regexp.MustCompile(`(?i)<h2[^>]*>(.*?)</h2>`).ReplaceAllString(s, "## $1\n\n")
	s = regexp.MustCompile(`(?i)<h3[^>]*>(.*?)</h3>`).ReplaceAllString(s, "### $1\n\n")
	// 粗体/斜体
	s = regexp.MustCompile(`(?i)<(?:strong|b)[^>]*>(.*?)</(?:strong|b)>`).ReplaceAllString(s, "**$1**")
	s = regexp.MustCompile(`(?i)<(?:em|i)[^>]*>(.*?)</(?:em|i)>`).ReplaceAllString(s, "*$1*")
	// 块引用
	s = regexp.MustCompile(`(?is)<blockquote[^>]*>(.*?)</blockquote>`).ReplaceAllString(s, "> $1\n\n")
	// 列表
	s = regexp.MustCompile(`(?i)<li[^>]*>(.*?)</li>`).ReplaceAllString(s, "- $1\n")
	// <hr>
	s = regexp.MustCompile(`(?i)<hr[^>]*/?>`).ReplaceAllString(s, "\n---\n\n")
	// 段落与换行
	s = regexp.MustCompile(`(?i)</p>`).ReplaceAllString(s, "\n\n")
	s = regexp.MustCompile(`(?i)<br\s*/?>`).ReplaceAllString(s, "\n")
	// 去掉剩余标签（保留标签间文字）
	s = regexp.MustCompile(`(?s)<style[^>]*>.*?</style>`).ReplaceAllString(s, "")
	s = regexp.MustCompile(`(?s)<script[^>]*>.*?</script>`).ReplaceAllString(s, "")
	s = regexp.MustCompile(`<[^>]+>`).ReplaceAllString(s, "")
	// HTML 实体
	s = strings.NewReplacer("&nbsp;", " ", "&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'").Replace(s)
	// 压缩3+连续空行
	s = regexp.MustCompile(`\n{3,}`).ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

// ListCallLogs GET /api/openapi/calls?limit=200 — 管理后台查看调用明细（需登录）
func (h *OpenAPIHandler) ListCallLogs(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "200"))
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	logs := make([]models.OpenAPICallLog, 0, limit)
	if err := h.db.Order("createdAt DESC").Limit(limit).Find(&logs).Error; err != nil {
		Error(c, http.StatusInternalServerError, "查询调用记录失败: "+err.Error())
		return
	}
	items := make([]gin.H, 0, len(logs))
	for _, l := range logs {
		iso, country := services.CountryByIP(l.IP)
		items = append(items, gin.H{
			"id":        l.ID,
			"agentName": l.AgentName,
			"ip":        l.IP,
			"country":   country,
			"countryIso": iso,
			"endpoint":  l.Endpoint,
			"method":    l.Method,
			"status":    l.Status,
			"createdAt": l.CreatedAt,
		})
	}
	Success(c, gin.H{
		"count": len(items),
		"logs":  items,
	})
}
