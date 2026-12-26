package handlers

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/raciel/rss-llm-tts/internal/models"
	"github.com/raciel/rss-llm-tts/internal/services"
	"github.com/rs/zerolog/log"
)

// JiafangHandler 甲方视觉处理器
type JiafangHandler struct {
	jiafangService *services.JiafangService
}

func NewJiafangHandler(jiafangService *services.JiafangService) *JiafangHandler {
	return &JiafangHandler{
		jiafangService: jiafangService,
	}
}

// GenerateReport 生成每日选题报告
// POST /api/jiafang/report
// 可选 body: {"newsIds":[1,2,3]}（指定文章） 或 {"hours":24}（选题窗口，默认24）
func (h *JiafangHandler) GenerateReport(c *gin.Context) {
	var req struct {
		NewsIDs []uint `json:"newsIds"`
		Hours   int    `json:"hours"`
	}
	c.ShouldBindJSON(&req)

	hours := req.Hours
	if hours <= 0 {
		hours = 24
	}

	report, err := h.jiafangService.GenerateReport(req.NewsIDs, hours)
	if err != nil {
		log.Error().Err(err).Msg("甲方视觉生成选题报告失败")
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"report":  report,
	})
}

// ListReports 选题报告列表（按日期倒序，可选 limit）
// GET /api/jiafang/reports?limit=20
func (h *JiafangHandler) ListReports(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	reports, err := h.jiafangService.ListReports(limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"count":   len(reports),
		"reports": reports,
	})
}

// GetReport 查看单个选题报告详情（含条目明细）
// GET /api/jiafang/reports/:id
func (h *JiafangHandler) GetReport(c *gin.Context) {
	idStr := c.Param("id")
	var id uint
	fmt.Sscanf(idStr, "%d", &id)
	report, err := h.jiafangService.GetReport(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"report":  report,
	})
}

// Candidates 查看选题窗口内的候选文章（含已推送标记）
// GET /api/jiafang/candidates?hours=24&includePushed=false
func (h *JiafangHandler) Candidates(c *gin.Context) {
	hours, _ := strconv.Atoi(c.Query("hours"))
	includePushed, _ := strconv.ParseBool(c.Query("includePushed"))

	newsList, pushed, err := h.jiafangService.GetCandidates(hours, includePushed)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// 组装每篇文章 + 是否已推送标记
	type candidate struct {
		News       models.News `json:"news"`
		Pushed     bool        `json:"pushed"`
		PushMediaID string    `json:"pushMediaId,omitempty"`
	}
	list := make([]candidate, 0, len(newsList))
	for _, n := range newsList {
		entry := candidate{News: n, Pushed: pushed[n.ID]}
		list = append(list, entry)
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"count":   len(newsList),
		"hours":   hours,
		"news":    list,
	})
}

// PublishItem 按选题报告条目成稿并推送到公众号草稿箱
// POST /api/jiafang/publish
// body: {"reportId":1, "index":2, "form":"公众号长文"}（form 可选，覆盖报告判断）
func (h *JiafangHandler) PublishItem(c *gin.Context) {
	var req struct {
		ReportID uint   `json:"reportId" binding:"required"`
		Index    int    `json:"index" binding:"required"`
		Form     string `json:"form"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	mediaID, dialogueID, err := h.jiafangService.PublishItem(req.ReportID, req.Index, req.Form)
	if err != nil {
		log.Error().Err(err).Msg("甲方视觉推送公众号草稿失败")
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success":     true,
		"message":     "成稿已推送到公众号草稿箱",
		"mediaId":     mediaID,
		"dialogueId":  dialogueID,
	})
}

// RunDaily 一键运行：生成选题报告并按优先级自动推送成稿
// POST /api/jiafang/run-daily
// body: {"hours":24, "autoPublish":true, "minPriority":"A+"}
func (h *JiafangHandler) RunDaily(c *gin.Context) {
	var req struct {
		Hours       int    `json:"hours"`
		AutoPublish *bool  `json:"autoPublish"`
		MinPriority string `json:"minPriority"`
	}
	c.ShouldBindJSON(&req)

	hours := req.Hours
	if hours <= 0 {
		hours = 24
	}
	autoPublish := false
	if req.AutoPublish != nil {
		autoPublish = *req.AutoPublish
	}

	report, results, err := h.jiafangService.RunDaily(hours, autoPublish, req.MinPriority)
	if err != nil {
		log.Error().Err(err).Msg("甲方视觉一键运行失败")
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"report":  report,
		"published": results,
	})
}

// ListPushedArticles 查看已推送成功的公众号文章列表
// GET /api/jiafang/pushed?limit=50
func (h *JiafangHandler) ListPushedArticles(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	logs, err := h.jiafangService.ListPushedArticles(limit)
	if err != nil {
		log.Error().Err(err).Msg("获取已推送文章列表失败")
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	items := make([]gin.H, 0, len(logs))
	for _, l := range logs {
		items = append(items, gin.H{
			"id":            l.ID,
			"newsId":        l.NewsID,
			"reportId":      l.ReportID,
			"dialogueId":    l.DialogueID,
			"title":         l.Title,
			"sourceTitle":   l.SourceTitle,
			"digest":        l.Digest,
			"mediaId":       l.MediaID,
			"form":          l.Form,
			"pushedAt":      l.PushedAt,
			"hasContent":    l.Content != "",
			"contentLength": len(l.Content),
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"count":   len(items),
		"articles": items,
	})
}

// GetPushedArticle 查看单篇已推送文章（含 HTML 正文）
// GET /api/jiafang/pushed/:id
func (h *JiafangHandler) GetPushedArticle(c *gin.Context) {
	var id uint
	if _, err := fmt.Sscanf(c.Param("id"), "%d", &id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的文章ID"})
		return
	}
	entry, err := h.jiafangService.GetPushedArticle(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "记录不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"article": entry,
	})
}

// SyncPushedArticle 从微信草稿箱同步单篇文章正文
// POST /api/jiafang/pushed/:id/sync
func (h *JiafangHandler) SyncPushedArticle(c *gin.Context) {
	var id uint
	if _, err := fmt.Sscanf(c.Param("id"), "%d", &id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的文章ID"})
		return
	}
	entry, err := h.jiafangService.SyncPushedArticleContent(id)
	if err != nil {
		log.Error().Err(err).Uint("id", id).Msg("同步微信草稿正文失败")
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "正文已同步",
		"article": entry,
	})
}

// SyncAllPushedArticles 批量同步所有缺少正文的已推送文章
// POST /api/jiafang/pushed/sync-all
func (h *JiafangHandler) SyncAllPushedArticles(c *gin.Context) {
	ok, failures, err := h.jiafangService.SyncAllPushedArticleContents()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"synced":  ok,
		"failed":  len(failures),
		"errors":  failures,
	})
}
