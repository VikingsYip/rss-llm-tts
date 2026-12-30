package services

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/raciel/rss-llm-tts/internal/models"
	"github.com/raciel/rss-llm-tts/internal/utils"
	"github.com/rs/zerolog/log"
	"gorm.io/gorm"
)

// ImageLLMService 图片生成模型服务（独立于文本推理模型，从系统设置读取配置）
type ImageLLMService struct {
	db     *gorm.DB
	client *http.Client
}

// ImageLLMConfig 图片模型配置
type ImageLLMConfig struct {
	APIURL string
	APIKey string
	Model  string
}

func NewImageLLMService(db *gorm.DB) *ImageLLMService {
	return &ImageLLMService{
		db:     db,
		client: &http.Client{Timeout: 240 * time.Second},
	}
}

// LoadConfig 从 MySQL 系统设置读取图片模型配置（apiKey 自动解密）
func (s *ImageLLMService) LoadConfig() (*ImageLLMConfig, error) {
	keys := []string{"image_llm_api_url", "image_llm_api_key", "image_llm_model"}
	var rows []models.Config
	if err := s.db.Where("`key` IN ?", keys).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取图片模型配置失败: %v", err)
	}
	values := make(map[string]string, len(rows))
	for _, c := range rows {
		v := c.Value
		if c.IsEncrypted && v != "" {
			decrypted, err := utils.Decrypt(v)
			if err != nil {
				return nil, fmt.Errorf("系统设置 %s 解密失败: %v", c.Key, err)
			}
			v = decrypted
		}
		values[c.Key] = v
	}
	return &ImageLLMConfig{
		APIURL: strings.TrimSpace(values["image_llm_api_url"]),
		APIKey: strings.TrimSpace(values["image_llm_api_key"]),
		Model:  strings.TrimSpace(values["image_llm_model"]),
	}, nil
}

// resolveEndpoint 兼容填写 Base URL（/v1）或完整端点（/v1/images/generations）
func resolveImageEndpoint(apiURL string) (string, error) {
	apiURL = strings.TrimSpace(apiURL)
	if apiURL == "" {
		return "", fmt.Errorf("未配置图片模型 API 地址（系统设置 → 图片生成模型）")
	}
	if !strings.HasPrefix(apiURL, "http://") && !strings.HasPrefix(apiURL, "https://") {
		return "", fmt.Errorf("图片模型 API 地址必须以 http:// 或 https:// 开头")
	}
	apiURL = strings.TrimRight(apiURL, "/")
	if strings.HasSuffix(apiURL, "/images/generations") {
		return apiURL, nil
	}
	return apiURL + "/images/generations", nil
}

// GenerateImage 调用 OpenAI 兼容的图像接口生成单张图片，返回图片字节与扩展名
func (s *ImageLLMService) GenerateImage(cfg *ImageLLMConfig, prompt, size string) ([]byte, string, error) {
	endpoint, err := resolveImageEndpoint(cfg.APIURL)
	if err != nil {
		return nil, "", err
	}
	if cfg.Model == "" {
		return nil, "", fmt.Errorf("未配置图片模型名称")
	}
	if size == "" {
		size = "1024x1024"
	}

	payload := map[string]interface{}{
		"model":  cfg.Model,
		"prompt": prompt,
		"n":      1,
		"size":   size,
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, "", err
	}

	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}

	log.Info().Str("url", endpoint).Str("model", cfg.Model).Msg("图片模型：开始生成文中图")

	t0 := time.Now()
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("图片模型请求失败: %v", err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("图片模型 HTTP %d: %s", resp.StatusCode, truncateImageLog(string(respBody), 400))
	}

	var result struct {
		Data []struct {
			B64JSON string `json:"b64_json"`
			URL     string `json:"url"`
		} `json:"data"`
		Error interface{} `json:"error"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, "", fmt.Errorf("图片模型响应解析失败: %v；响应: %s", err, truncateImageLog(string(respBody), 400))
	}
	if len(result.Data) == 0 {
		return nil, "", fmt.Errorf("图片模型未返回图片数据（error=%v，响应: %s）", result.Error, truncateImageLog(string(respBody), 400))
	}
	item := result.Data[0]
	if item.B64JSON != "" {
		img, err := base64.StdEncoding.DecodeString(item.B64JSON)
		if err != nil {
			return nil, "", fmt.Errorf("图片 base64 解码失败: %v", err)
		}
		log.Info().Int("bytes", len(img)).Dur("elapsed", time.Since(t0)).Msg("图片模型：文中图生成成功")
		return img, "png", nil
	}
	if item.URL != "" {
		imgResp, err := s.client.Get(item.URL)
		if err != nil {
			return nil, "", fmt.Errorf("下载图片模型返回的图片失败: %v", err)
		}
		defer imgResp.Body.Close()
		img, err := io.ReadAll(imgResp.Body)
		if err != nil {
			return nil, "", err
		}
		ext := "png"
		if strings.Contains(imgResp.Header.Get("Content-Type"), "jpeg") {
			ext = "jpg"
		}
		log.Info().Int("bytes", len(img)).Dur("elapsed", time.Since(t0)).Msg("图片模型：文中图生成成功")
		return img, ext, nil
	}
	return nil, "", fmt.Errorf("图片模型返回的图片数据为空")
}

func truncateImageLog(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) > max {
		return s[:max] + "..."
	}
	return s
}

// TestImageLLM 测试图片模型连通性；若 override 非空则优先使用表单传入的配置
func (s *ImageLLMService) TestImageLLM(override map[string]string) (map[string]interface{}, error) {
	cfg, err := s.LoadConfig()
	if err != nil {
		return map[string]interface{}{"success": false, "message": err.Error()}, nil
	}
	if override != nil {
		if v, ok := override["apiUrl"]; ok {
			cfg.APIURL = strings.TrimSpace(v)
		}
		if v, ok := override["apiKey"]; ok {
			cfg.APIKey = strings.TrimSpace(v)
		}
		if v, ok := override["model"]; ok {
			cfg.Model = strings.TrimSpace(v)
		}
	}
	endpoint, err := resolveImageEndpoint(cfg.APIURL)
	if err != nil {
		return map[string]interface{}{"success": false, "message": err.Error()}, nil
	}
	if cfg.Model == "" {
		return map[string]interface{}{"success": false, "message": "请先填写图片模型名称"}, nil
	}

	t0 := time.Now()
	_, _, err = s.GenerateImage(cfg, "极简商务信息图，深蓝底色配金色线条，一个简洁的圆形徽章", "1024x1024")
	responseTime := time.Since(t0).Milliseconds()
	if err != nil {
		return map[string]interface{}{
			"success": false,
			"message": fmt.Sprintf("图片模型测试失败（%s）: %v", endpoint, err),
			"data":    map[string]interface{}{"responseTime": responseTime, "endpoint": endpoint},
		}, nil
	}
	return map[string]interface{}{
		"success": true,
		"message": "图片模型连接测试成功",
		"data":    map[string]interface{}{"responseTime": responseTime, "endpoint": endpoint},
	}, nil
}
