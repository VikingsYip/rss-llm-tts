package services

import (
	"net/url"
	"strings"
)

// defaultProxyDomains 默认走代理的海外域名后缀。
// 只有命中这些域名的 RSS 源/正文链接才会使用 HTTP 代理，其余保持直连，
// 避免国内源绕道境外出口导致变慢或被限制。
var defaultProxyDomains = []string{
	// 视频 / 海外内容平台
	"youtube.com", "youtu.be", "ytimg.com", "google.com", "googleapis.com",
	"blogger.com", "blogspot.com", "substack.com", "medium.com", "reddit.com",
	"x.com", "twitter.com", "facebook.com", "instagram.com", "linkedin.com",
	"tiktok.com", "dev.to", "hashnode.dev", "hackernoon.com",
	// 技术 / 开发者社区
	"github.com", "github.io", "gitlab.com", "huggingface.co", "stackoverflow.com",
	"npmjs.com", "pypi.org", "docker.com", "kubernetes.io", "apache.org",
	"mozilla.org", "w3.org", "ietf.org", "devops.com", "thenewstack.io",
	"infoq.com", "dzone.com", "codepen.io", "replit.com", "vercel.com",
	"cloudflare.com", "netlify.com", "heroku.com",
	// 海外 AI / 科技公司官方博客
	"openai.com", "anthropic.com", "deepmind.google", "ai.meta.com", "meta.com",
	"microsoft.com", "azure.com", "aws.amazon.com", "amazon.com", "cloud.google.com",
	"nvidia.com", "stripe.com", "sequoiacap.com", "a16z.com", "ycombinator.com",
	"paulgraham.com", "notion.so", "figma.com", "canva.com", "airbnb.com",
	"uber.com", "shopify.com", "shopify.dev", "snowflake.com", "databricks.com",
	// 海外媒体 / 独立博客 / 学术
	"latent.space", "simonwillison.net", "arxiv.org", "techcrunch.com",
	"theverge.com", "wired.com", "arstechnica.com", "venturebeat.com",
	"bloomberg.com", "reuters.com", "bbc.com", "bbc.co.uk", "nytimes.com",
	"wsj.com", "ft.com", "economist.com", "zdnet.com", "cnet.com",
	"engadget.com", "9to5mac.com", "macrumors.com", "tomshardware.com",
	"theinformation.com", "semianalysis.com", "import.ai", "futuretools.io",
	"huggingface.blog", "distill.pub", "lilianweng.github.io",
}

// splitDomainList 解析逗号/分号/换行分隔的域名列表
func splitDomainList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	raw = strings.NewReplacer(";", ",", "\n", ",", "\r", ",").Replace(raw)
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// normalizeHostPattern 把域名规则标准化为可匹配 host 的后缀
func normalizeHostPattern(pattern string) string {
	p := strings.ToLower(strings.TrimSpace(pattern))
	p = strings.TrimPrefix(p, "http://")
	p = strings.TrimPrefix(p, "https://")
	if i := strings.IndexAny(p, "/?"); i >= 0 {
		p = p[:i]
	}
	if i := strings.LastIndex(p, ":"); i >= 0 && !strings.Contains(p, "]") {
		p = p[:i]
	}
	p = strings.TrimPrefix(p, "*.")
	p = strings.TrimPrefix(p, ".")
	return strings.TrimSuffix(p, ".")
}

// hostMatchesPattern 判断 host 是否命中域名规则（支持后缀匹配）
func hostMatchesPattern(host, pattern string) bool {
	p := normalizeHostPattern(pattern)
	if p == "" || host == "" {
		return false
	}
	return host == p || strings.HasSuffix(host, "."+p)
}

// proxyForURL 根据目标 URL 与系统设置决定是否走代理。
// 优先级：开关关闭/地址为空 → 直连；命中 no_proxy → 直连；
// 命中海外域名（内置 + 用户配置 proxy_domains）→ 走代理；其余 → 直连。
func (s *RssService) proxyForURL(rawURL string) (string, bool) {
	configs := map[string]string{}
	if s.configSvc != nil {
		if c, err := s.configSvc.GetAllConfigs(); err == nil {
			configs = c
		}
	}

	proxyEnabled := s.config.Proxy.Enabled
	if val, ok := configs["http_proxy_enabled"]; ok {
		proxyEnabled = val == "true"
	}
	proxyURL := s.config.Proxy.URL
	if val, ok := configs["http_proxy_url"]; ok && val != "" {
		proxyURL = val
	} else if val, ok := configs["http_proxy"]; ok && val != "" {
		proxyURL = val
	}
	if !proxyEnabled || proxyURL == "" {
		return "", false
	}

	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())

	for _, p := range splitDomainList(configs["no_proxy"]) {
		if hostMatchesPattern(host, p) {
			return "", false
		}
	}

	domains := make([]string, 0, len(defaultProxyDomains)+8)
	domains = append(domains, defaultProxyDomains...)
	domains = append(domains, splitDomainList(configs["proxy_domains"])...)
	for _, p := range domains {
		if hostMatchesPattern(host, p) {
			return proxyURL, true
		}
	}
	return "", false
}
