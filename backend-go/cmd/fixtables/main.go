package main

import (
	"fmt"

	"github.com/raciel/rss-llm-tts/internal/models"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func main() {
	dsn := "root:Fl123456@tcp(127.0.0.1:3306)/rss_llm_tts?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		fmt.Println("连接失败:", err)
		return
	}
	if err := db.AutoMigrate(&models.JiafangReport{}, &models.JiafangPushLog{}); err != nil {
		fmt.Println("建表失败:", err)
		return
	}
	fmt.Println("jiafang_reports 和 jiafang_push_logs 表创建成功")
}
