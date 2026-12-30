package services

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestJiafangBrandFooterAndDigest(t *testing.T) {
	// 1. 对话稿 / 口播稿 HTML 必须带标准品牌介绍声明
	for name, html := range map[string]string{
		"dialogue": buildJiafangDialogueHTML("测试标题", []Round{{Speaker: "叶总", Text: "开场判断"}}, nil),
		"mono":     buildMonologueHTML("测试标题", "开场判断。\n\n展开说明。", nil),
	} {
		if !strings.Contains(html, "关于「甲方视觉」公众号") || !strings.Contains(html, "叶健毅") {
			t.Errorf("%s 缺少标准品牌介绍声明", name)
		}
		if !strings.Contains(html, jiafangLogoURL) {
			t.Errorf("%s 缺少文末品牌 logo", name)
		}
		if strings.Contains(html, "不看热闹，看落地") {
			t.Errorf("%s 仍含旧版单行页脚", name)
		}
	}

	// 2. 长文 HTML（模型输出）自动补齐，且幂等
	article := `<section><p>正文内容</p></section>`
	out := ensureJiafangBrandFooter(article)
	if strings.Count(out, "关于「甲方视觉」公众号") != 1 {
		t.Errorf("品牌声明应恰好出现一次，实际 %d", strings.Count(out, "关于「甲方视觉」公众号"))
	}
	if strings.Index(out, "正文内容") > strings.Index(out, "关于「甲方视觉」公众号") {
		t.Errorf("品牌声明应位于正文之后")
	}
	out2 := ensureJiafangBrandFooter(out)
	if out2 != out {
		t.Errorf("重复调用应幂等")
	}

	// 3. 摘要规范：短、甲方立场、剔除品牌声明、避免 45004
	cases := []struct{ raw, html, title string }{
		{"AI碰生产前，先问清权限、校验、回滚和责任。", "<p>正文</p>", "标题"},
		{"这不是一条普通招聘新闻。对甲方来说，更值得看的是：AI竞争已经从拼模型，走到拼谁能把模型接进真实业务。", "", "标题"},
		{"", `<section><p>叶总：今天聊AI落地。企业最该算的不是模型单价，而是出事以后谁担责。</p>` + jiafangBrandFooterHTML + `</section>`, "标题"},
		{"", "开场判断：AI进生产之前，先把权限和回滚讲清楚。\n\n后面展开说明。", "标题"},
	}
	for i, c := range cases {
		got := normalizeJiafangDigest(c.raw, c.html, c.title)
		n := utf8.RuneCountInString(got)
		if n == 0 || n > jiafangDigestMaxRunes {
			t.Errorf("case %d 摘要长度=%d 违规: %q", i, n, got)
		}
		if strings.Contains(got, "叶健毅") || strings.Contains(got, "关于「甲方视觉」") {
			t.Errorf("case %d 摘要混入品牌声明: %q", i, got)
		}
		if strings.Contains(got, "<") || strings.Contains(got, ">") {
			t.Errorf("case %d 摘要含HTML标签: %q", i, got)
		}
		t.Logf("case %d digest(%d字): %s", i, n, got)
	}
}
