package services

import (
	"net"
	"os"
	"strings"
	"sync"

	"github.com/oschwald/maxminddb-golang"
	"github.com/rs/zerolog/log"
)

var (
	geoDB   *maxminddb.Reader
	geoOnce sync.Once
	geoMu   sync.RWMutex
)

type geoRecord struct {
	Country struct {
		ISOCode string            `maxminddb:"iso_code"`
		Names   map[string]string `maxminddb:"names"`
	} `maxminddb:"country"`
}

// geoDBPath GeoLite2 国家库路径
func geoDBPath() string {
	for _, p := range []string{
		"/var/lib/rss-llm-tts/geoip/GeoLite2-Country.mmdb",
		"./geoip/GeoLite2-Country.mmdb",
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// initGeoDB 懒加载 GeoIP 库（库缺失时降级为空，不影响服务）
func initGeoDB() {
	geoOnce.Do(func() {
		p := geoDBPath()
		if p == "" {
			log.Info().Msg("GeoIP 库未找到，国家归属功能降级为空")
			return
		}
		db, err := maxminddb.Open(p)
		if err != nil {
			log.Warn().Err(err).Msg("GeoIP 库打开失败，国家归属功能降级")
			return
		}
		geoMu.Lock()
		geoDB = db
		geoMu.Unlock()
		log.Info().Str("path", p).Msg("GeoIP 国家库已加载")
	})
}

// CountryByIP 查询 IP 归属国家（返回 ISO 代码如 "CN" 和中文名；查不到返回空字符串）
func CountryByIP(ip string) (isoCode, nameZh string) {
	initGeoDB()
	geoMu.RLock()
	db := geoDB
	geoMu.RUnlock()
	if db == nil {
		return "", ""
	}
	// 去掉 IPv6 映射前缀
	ip = strings.TrimSpace(ip)
	if strings.HasPrefix(ip, "::ffff:") {
		ip = strings.TrimPrefix(ip, "::ffff:")
	}
	var rec geoRecord
	if err := db.Lookup(net.ParseIP(ip), &rec); err != nil {
		return "", ""
	}
	iso := rec.Country.ISOCode
	name := rec.Country.Names["zh-CN"]
	if name == "" {
		name = rec.Country.Names["en"]
	}
	return iso, name
}

// CloseGeoDB 关闭 GeoIP 库
func CloseGeoDB() {
	geoMu.RLock()
	db := geoDB
	geoMu.RUnlock()
	if db != nil {
		db.Close()
	}
}
