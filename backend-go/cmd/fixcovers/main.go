package main

import (
	"fmt"
	"os"
	"time"

	"github.com/raciel/rss-llm-tts/internal/config"
	"github.com/raciel/rss-llm-tts/internal/models"
	"github.com/raciel/rss-llm-tts/internal/services"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// 一次性运维工具：重新生成指定时段已推送公众号文章的封面并更新微信草稿
func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		panic(err)
	}
	db, err := gorm.Open(mysql.Open(cfg.GetDSN()), &gorm.Config{})
	if err != nil {
		panic(err)
	}
	wechat := services.NewWeChatMPService(db)
	jiafang := services.NewJiafangService(db, nil, wechat, cfg.Storage.UploadPath)

	var logs []models.JiafangPushLog
	start := time.Date(2026, 12, 27, 21, 20, 0, 0, time.Local)
	end := time.Date(2026, 12, 27, 22, 0, 0, 0, time.Local)
	if err := db.Where("pushedAt BETWEEN ? AND ?", start, end).Order("pushedAt ASC").Find(&logs).Error; err != nil {
		panic(err)
	}
	fmt.Printf("found %d pushed records\n", len(logs))
	failed := 0
	for _, r := range logs {
		thumb, err := jiafang.RepairDraftCover(r.MediaID, r.Title)
		if err != nil {
			fmt.Printf("FAIL id=%d title=%s err=%v\n", r.ID, r.Title, err)
			failed++
		} else {
			fmt.Printf("OK   id=%d title=%s newThumb=%s\n", r.ID, r.Title, thumb)
		}
	}
	if failed > 0 {
		os.Exit(1)
	}
}
