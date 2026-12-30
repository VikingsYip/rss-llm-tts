package services

import (
	"strings"
	"testing"
)

func TestParseJSONLooseWithRawQuotes(t *testing.T) {
	raw := "```json\n{\n  \"title\": \"算力议价权\",\n  \"digest\": \"摘要\",\n  \"html\": \"<section><p style=\\\"margin:0 0 6px;\\\">① 算力采购从\"没得选\"进入\"二选一甚至三选一\"，议价天平第一次往甲方这边倾斜。</p></section>\"\n}\n```\n补充说明：以上为生成结果"
	var art JiafangArticleResult
	if err := parseJSONLoose(raw, &art); err != nil {
		t.Fatalf("parseJSONLoose failed: %v", err)
	}
	if art.Title != "算力议价权" {
		t.Fatalf("bad title: %q", art.Title)
	}
	if !strings.Contains(art.HTML, "没得选") || !strings.Contains(art.HTML, "二选一甚至三选一") {
		t.Fatalf("bad html: %q", art.HTML)
	}
}
