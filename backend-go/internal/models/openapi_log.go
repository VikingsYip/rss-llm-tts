package models

import (
	"time"
)

// OpenAPICallLog 开放API调用日志（记录每次外部 Agent 调用的 IP / 时间 / Agent 名称）
type OpenAPICallLog struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	AgentName string    `gorm:"column:agentName;size:200;index" json:"agentName"` // 调用方自报的 Agent 名称
	IP        string    `gorm:"column:ip;size:64;index" json:"ip"`                // 调用方 IP（取 X-Forwarded-For 首个或 RemoteAddr）
	Endpoint  string    `gorm:"column:endpoint;size:200" json:"endpoint"`         // 被调用的接口路径
	Method    string    `gorm:"column:method;size:10" json:"method"`
	Status    int       `gorm:"column:status" json:"status"`
	CreatedAt time.Time `gorm:"column:createdAt" json:"createdAt"`
}

func (OpenAPICallLog) TableName() string {
	return "openapi_call_logs"
}
