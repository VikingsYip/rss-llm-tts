package models

import (
	"time"
)

// JiafangReport 甲方视觉每日选题报告
type JiafangReport struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Date         string    `gorm:"column:date;size:20;index" json:"date"` // 报告日期 YYYY-MM-DD
	Hours        int       `gorm:"column:hours;default:24" json:"hours"` // 选题窗口（小时）
	NewsCount    int       `gorm:"column:newsCount;default:0" json:"newsCount"`     // 候选文章数
	ItemsCount   int       `gorm:"column:itemsCount;default:0" json:"itemsCount"`   // 报告条目数
	Status       string    `gorm:"column:status;size:50;default:'completed'" json:"status"`
	Content      string    `gorm:"column:content;type:text" json:"content"` // 报告条目 JSON（items 数组）
	ErrorMessage string    `gorm:"column:errorMessage;type:text" json:"errorMessage"`
	CreatedAt    time.Time `gorm:"column:createdAt" json:"createdAt"`
	UpdatedAt    time.Time `gorm:"column:updatedAt" json:"updatedAt"`
}

func (JiafangReport) TableName() string {
	return "jiafang_reports"
}

// JiafangPushLog 甲方视觉推送日志（用于自动排除已推送过的文章，并保存成稿正文供系统内回看）
type JiafangPushLog struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	NewsID      uint      `gorm:"column:newsId;index" json:"newsId"`
	ReportID    uint      `gorm:"column:reportId" json:"reportId"`
	DialogueID  uint      `gorm:"column:dialogueId" json:"dialogueId"`
	Title       string    `gorm:"column:title;size:500" json:"title"`
	SourceTitle string    `gorm:"column:sourceTitle;size:500" json:"sourceTitle"`
	Digest      string    `gorm:"column:digest;type:text" json:"digest"`
	Content     string    `gorm:"column:content;type:longtext" json:"content"` // 公众号成稿 HTML 正文
	MediaID     string    `gorm:"column:mediaId;size:200" json:"mediaId"`
	Form        string    `gorm:"column:form;size:50" json:"form"` // 公众号长文 / 单人口播 / 对话稿
	PushedAt    time.Time `gorm:"column:pushedAt" json:"pushedAt"`
}

func (JiafangPushLog) TableName() string {
	return "jiafang_push_logs"
}
