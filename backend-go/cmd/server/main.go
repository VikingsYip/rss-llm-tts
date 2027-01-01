package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/raciel/rss-llm-tts/internal/config"
	"github.com/raciel/rss-llm-tts/internal/database"
	"github.com/raciel/rss-llm-tts/internal/handlers"
	"github.com/raciel/rss-llm-tts/internal/middleware"
	"github.com/raciel/rss-llm-tts/internal/services"
	"github.com/rs/zerolog/log"
)

func main() {
	// 初始化日志
	middleware.InitLogger("./logs")
	log.Info().Msg("=== RSS-LLM-TTS Backend (Go) 启动中 ===")

	// 加载配置
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatal().Err(err).Msg("配置加载失败")
		return
	}

	// 等待数据库连接
	log.Info().Msg("正在连接数据库...")
	if err := config.WaitForDB(cfg.GetDSN(), 10, 3*time.Second); err != nil {
		log.Fatal().Err(err).Msg("数据库连接失败")
		return
	}

	// 初始化数据库
	db, err := database.InitDB(cfg)
	if err != nil {
		log.Fatal().Err(err).Msg("数据库初始化失败")
		return
	}
	defer database.CloseDB()

	// 初始化服务
	configService := services.NewConfigService(db, cfg)
	newsService := services.NewNewsService(db)
	rssService := services.NewRssService(db, cfg, configService)
	// 初始化任务日志服务
	jobLogService := services.NewJobLogService(db)
	// 初始化微信公众号服务
	wechatMPService := services.NewWeChatMPService(db)
	// 获取配置供各服务使用
	appConfigs, _ := configService.GetAllConfigs()
	llmService := services.NewLLMService(db, cfg, appConfigs)
	ttsService := services.NewTTSService(db, cfg, appConfigs)
	dialogueService := services.NewDialogueService(db, llmService, ttsService, newsService, configService)
	// 初始化每日任务服务
	dailyTaskService := services.NewDailyTaskService(db, llmService, wechatMPService, cfg)
	// 初始化甲方视觉服务（每日选题报告 + 公众号草稿推送）
	jiafangService := services.NewJiafangService(db, llmService, wechatMPService, cfg.Storage.UploadPath)

	// 初始化调度器
	scheduler := services.NewScheduler(rssService, jobLogService, dailyTaskService)
	if err := scheduler.Start(); err != nil {
		log.Error().Err(err).Msg("调度器启动失败")
	}

	// 启动内存监控
	services.StartMemoryMonitor(5 * time.Minute)

	// 创建Gin引擎
	r := gin.Default()

	// 添加中间件
	r.Use(middleware.CORS())
	r.Use(middleware.Logger())

	// 创建处理器
	rssHandler := handlers.NewRssHandler(rssService, newsService)
	newsHandler := handlers.NewNewsHandler(newsService)
	dialogueHandler := handlers.NewDialogueHandler(dialogueService)
	configHandler := handlers.NewConfigHandler(configService)
	jobHandler := handlers.NewJobHandler(jobLogService)
	wechatMPHandler := handlers.NewWeChatMPHandler(wechatMPService)
	dailyTaskHandler := handlers.NewDailyTaskHandler(dailyTaskService, scheduler)
	jiafangHandler := handlers.NewJiafangHandler(jiafangService)
	authHandler := handlers.NewAuthHandler(db)
	openAPIHandler := handlers.NewOpenAPIHandler(db)
	// 初始化登录账号（仅当账号不存在时创建，密码来自 AUTH_USER / AUTH_PASSWORD）
	if err := authHandler.EnsureUser(os.Getenv("AUTH_USER"), os.Getenv("AUTH_PASSWORD")); err != nil {
		log.Error().Err(err).Msg("初始化登录账号失败")
	}

	// 健康检查
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"success":   true,
			"message":   "服务运行正常",
			"timestamp": time.Now().Format(time.RFC3339),
			"version":   "Go 1.0",
		})
	})

	// nginx auth_request 内部校验端点
	r.GET("/auth/verify", authHandler.Verify)

	// API路由
	api := r.Group("/api")
	{
		// 认证路由（放行：验证码、登录、登出、登录状态）
		auth := api.Group("/auth")
		{
			auth.GET("/captcha", authHandler.Captcha)
			auth.POST("/login", authHandler.Login)
			auth.POST("/logout", authHandler.Logout)
			auth.GET("/me", authHandler.Me)
		}
		// 微信服务器回调（无浏览器 Cookie，放行）
		r.GET("/api/wechat-mp/callback", wechatMPHandler.VerifyServer)

		// 以下所有业务 API 均需登录
		api.Use(middleware.AuthRequired())

		// RSS路由
		rss := api.Group("/rss")
		{
			rss.GET("/feeds", rssHandler.GetFeeds)
			rss.POST("/feeds", rssHandler.AddFeed)
			rss.PUT("/feeds/:id", rssHandler.UpdateFeed)
			rss.DELETE("/feeds/:id", rssHandler.DeleteFeed)
			rss.PUT("/feeds/batch-update", rssHandler.BatchUpdateFeeds)
			rss.POST("/feeds/validate", rssHandler.ValidateFeed)
			rss.POST("/feeds/:id/fetch", rssHandler.FetchFeed)
			rss.POST("/feeds/fetch-all", rssHandler.FetchAllFeeds)
			rss.GET("/jobs/status", func(c *gin.Context) {
				handlers.Success(c, scheduler.GetStatus())
			})
			rss.POST("/jobs/reload", func(c *gin.Context) {
				if err := scheduler.Reload(); err != nil {
					handlers.Error(c, 500, err.Error())
					return
				}
				handlers.Success(c, gin.H{"message": "定时任务已重新加载"})
			})
			rss.POST("/jobs/trigger/:id", func(c *gin.Context) {
				idStr := c.Param("id")
				var id uint
				fmt.Sscanf(idStr, "%d", &id)
				if err := scheduler.TriggerManual(id); err != nil {
					handlers.Error(c, 500, err.Error())
					return
				}
				handlers.Success(c, gin.H{"message": "任务已触发"})
			})
			// 任务日志路由
			rss.GET("/job-logs", jobHandler.GetLogs)
			rss.GET("/job-logs/:id", jobHandler.GetLogByID)
			rss.GET("/job-logs/stats", jobHandler.GetStats)
			rss.GET("/job-logs/running", jobHandler.GetRunningCount)
			rss.POST("/cleanup", func(c *gin.Context) {
				count := scheduler.CleanupOldNews()
				handlers.Success(c, gin.H{"deleted": count})
			})
		}

		// 新闻路由
		news := api.Group("/news")
		{
			news.GET("", newsHandler.GetNews)
			news.GET("/categories", newsHandler.GetCategories)
			news.GET("/:id", newsHandler.GetNewsDetail)
			news.PUT("/:id/status", newsHandler.UpdateNewsStatus)
			news.GET("/stats/overview", newsHandler.GetNewsStats)
			news.GET("/stats/dashboard", newsHandler.GetDashboardStats)
			news.GET("/stats/categories", newsHandler.GetCategoryStats)
		}

		// 对话路由
		dialogue := api.Group("/dialogue")
		{
			dialogue.POST("", dialogueHandler.CreateDialogue)
			dialogue.GET("", dialogueHandler.GetDialogues)
			dialogue.GET("/:id", dialogueHandler.GetDialogueDetail)
			dialogue.DELETE("/:id", dialogueHandler.DeleteDialogue)
			dialogue.POST("/:id/generate", dialogueHandler.GenerateDialogueContent)
			dialogue.PUT("/:id/status", dialogueHandler.UpdateDialogueStatus)
			dialogue.GET("/stats/overview", dialogueHandler.GetDialogueStats)
		}

		// 配置路由
		config := api.Group("/config")
		{
			config.GET("", configHandler.GetConfigs)
			config.PUT("", configHandler.UpdateConfig)
			config.PUT("/batch", configHandler.BatchUpdateConfig)
			config.POST("/system", configHandler.SaveSystemSettings)
			config.GET("/:key", configHandler.GetConfig)
			config.DELETE("/:key", configHandler.DeleteConfig)
			config.POST("/test/llm", configHandler.TestLLM)
			config.POST("/test/image-llm", configHandler.TestImageLLM)
			config.POST("/test/tts", configHandler.TestTTS)
			config.POST("/test/proxy", configHandler.TestProxy)		}

		// 微信公众号配置
		wechat := api.Group("/wechat-mp")
		{
			wechat.GET("/config", wechatMPHandler.GetConfig)
			wechat.POST("/config", wechatMPHandler.SaveConfig)
			wechat.POST("/test", wechatMPHandler.TestSend)
			wechat.POST("/dialogue/:id/push", wechatMPHandler.PushDialogueAsText)
			wechat.POST("/dialogue/:id/draft", wechatMPHandler.PushDialogueToDraft)
			wechat.POST("/drafts/article", wechatMPHandler.CreateArticleDraft)
			wechat.POST("/test-token", wechatMPHandler.TestToken)		}

		// 每日定时任务配置
		dailyTask := api.Group("/daily-task")
		{
			dailyTask.GET("/config", dailyTaskHandler.GetConfig)
			dailyTask.POST("/config", dailyTaskHandler.SaveConfig)
			dailyTask.POST("/trigger", dailyTaskHandler.Trigger)
			dailyTask.GET("/logs", dailyTaskHandler.GetLogs)
		}

		// 甲方视觉路由（每日选题报告 + 公众号草稿推送）
		jiafang := api.Group("/jiafang")
		{
			jiafang.POST("/report", jiafangHandler.GenerateReport)
			jiafang.GET("/reports", jiafangHandler.ListReports)
			jiafang.GET("/reports/:id", jiafangHandler.GetReport)
			jiafang.GET("/candidates", jiafangHandler.Candidates)
			jiafang.POST("/publish", jiafangHandler.PublishItem)
			jiafang.POST("/run-daily", jiafangHandler.RunDaily)
			jiafang.GET("/pushed", jiafangHandler.ListPushedArticles)
			jiafang.POST("/pushed/sync-all", jiafangHandler.SyncAllPushedArticles)
			jiafang.GET("/pushed/:id", jiafangHandler.GetPushedArticle)
			

		// 开放API调用记录（管理后台用，需登录）
		openapiAdmin := api.Group("/openapi")
		{
			openapiAdmin.GET("/calls", openAPIHandler.ListCallLogs)
			openapiAdmin.GET("/stats/calls", openAPIHandler.CallStats)
		}
		}
	}

	// 开放 API（免登录，供其他 Agent 调用；调用会记入 openapi_call_logs）
	open := r.Group("/open/v1")
	{
		open.GET("/overview", openAPIHandler.Overview)
		open.GET("/articles", openAPIHandler.ListArticles)
		open.GET("/articles/:id", openAPIHandler.GetArticle)
		open.GET("/search", openAPIHandler.Search)
		open.GET("/stats/calls", openAPIHandler.CallStats)
		open.GET("/openapi.json", openAPIHandler.OpenAPISpec)
	}

	// 启动服务器
	addr := fmt.Sprintf(":%s", cfg.Server.Port)
	log.Info().Str("addr", addr).Msg("服务器启动成功")

	// 优雅关闭
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		if err := r.Run(addr); err != nil {
			log.Fatal().Err(err).Msg("服务器启动失败")
		}
	}()

	<-quit
	log.Info().Msg("正在关闭服务器...")

	// 停止调度器
	scheduler.Stop()

	log.Info().Msg("服务器已关闭")
}
