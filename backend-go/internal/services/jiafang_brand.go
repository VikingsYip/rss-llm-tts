package services

import (
	"strings"
	"unicode/utf8"
)

// jiafangLogoURL 甲方视觉品牌 logo，已通过微信 cgi-bin/media/uploadimg 上传至公众号正文图床。
// 本地源文件：backend-go/uploads/brand/jiafang_logo.png；更换 logo 时需重新上传并更新此 URL。
const jiafangLogoURL = "http://mmbiz.qpic.cn/mmbiz_png/T6fO8ka3CwARD0WR4Dy6dOuEeiaVENdW3Y44U4umKl0DXZkD7FwcVB3T5DkwBwGTw76C9oeQibshR3YI5KJPriaicwtnlOGKacv4cTr3hyOiboy4/0?from=appmsg"

// jiafangBrandFooterHTML 来自「甲方视觉」技能 SKILL.md 的品牌介绍页脚（每篇公众号文章必加），
// 末尾附甲方视觉品牌 logo。核心信息：IP 名称「甲方视觉」、出品人叶健毅、甲方立场 AI 商业评论、不为厂商代言只为甲方发声。
const jiafangBrandFooterHTML = `<div style="margin-top: 48px; padding: 24px; background: #f7f8fa; border-radius: 12px; border-left: 4px solid #c9a84c;">
  <div style="font-size: 15px; font-weight: bold; color: #1a1a2e; margin-bottom: 10px;">🔔 关于「甲方视觉」公众号</div>
  <div style="font-size: 13px; color: #555; line-height: 1.8;">
    「甲方视觉」是叶健毅出品的商业评论IP，聚焦AI浪潮中<span style="color: #c9a84c;">真实买家的决策逻辑</span>——不是技术趋势，不是厂商宣传，而是企业采购者、AI负责人、管理层真正关心的账本、风险和组织落地。<br><br>
    我们不做旁观者视角的总结，每一期都站在甲方立场发声。
  </div>
  <div style="text-align: center; margin-top: 20px;">
    <img src="` + jiafangLogoURL + `" alt="甲方视觉" style="width: 160px; height: 160px; display: block; margin: 0 auto; border-radius: 8px;" />
  </div>
</div>`

// jiafangLegacyFooterHTML 旧版单行页脚，替换为标准品牌介绍块时移除
const jiafangLegacyFooterHTML = `<p style="color:#999;font-size:12px;text-align:center;margin:20px 0 0 0;">甲方视觉 ｜ 不看热闹，看落地</p>`

// jiafangDigestGuide 来自「甲方视觉」技能references的公众号摘要规范：
// 简短紧凑、站在甲方立场点出商业张力或决策提醒，不复述新闻，避免微信 45004 摘要超长。
const jiafangDigestGuide = `digest 写一句话摘要（40字以内）：站在甲方立场点出商业张力、决策逻辑或落地提醒，不要复述新闻，也不要用"随着……"式报告腔。参考技能里的合格样例：
- AI碰生产前，先问清权限、校验、回滚和责任。
- 企业用 AI，正在从个人会不会写 prompt，走向公司能不能把经验沉淀成可复用流程。
- 这不是一条普通招聘新闻。对甲方来说，更值得看的是：AI竞争已经从拼模型，走到拼谁能把模型接进真实业务。`

const jiafangDigestMaxRunes = 60

// ensureJiafangBrandFooter 确保每篇公众号文章末尾都带有标准「关于甲方视觉」品牌介绍页脚。
// 幂等：已有标准声明块则只清理旧版单行页脚；否则在 </section>/</article>/</body> 前插入。
func ensureJiafangBrandFooter(content string) string {
	if content == "" {
		return jiafangBrandFooterHTML
	}
	content = strings.ReplaceAll(content, jiafangLegacyFooterHTML, "")
	content = strings.ReplaceAll(content, "甲方视觉 ｜ 不看热闹，看落地", "")
	if strings.Contains(content, "关于「甲方视觉」公众号") && strings.Contains(content, "叶健毅") {
		return content
	}

	lower := strings.ToLower(content)
	for _, closing := range []string{"</section>", "</article>", "</body>"} {
		if idx := strings.LastIndex(lower, closing); idx >= 0 {
			return strings.TrimRight(content[:idx], " \t\r\n") + "\n" + jiafangBrandFooterHTML + "\n" + content[idx:]
		}
	}
	return strings.TrimRight(content, " \t\r\n") + "\n" + jiafangBrandFooterHTML
}

// normalizeJiafangDigest 按技能摘要规范把任意来源文本压成微信安全的紧凑一句话摘要。
// 优先用模型生成的 digest；为空时从正文（剔除品牌声明）或标题提取。
func normalizeJiafangDigest(raw, htmlContent, title string) string {
	src := strings.TrimSpace(raw)
	if src == "" {
		src = stripHTMLTags(htmlContent)
	}
	if src == "" {
		src = strings.TrimSpace(title)
	}
	// 避免品牌声明块被带进摘要
	if idx := strings.Index(src, "关于「甲方视觉」公众号"); idx >= 0 {
		src = src[:idx]
	}
	if idx := strings.Index(src, "「甲方视觉」是叶健毅出品"); idx >= 0 {
		src = src[:idx]
	}

	text := strings.Join(strings.Fields(stripHTMLTags(src)), " ")
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}

	// 按中文句末标点分句，取开头有判断力的 1~2 句，控制在 60 字以内
	sentences := splitDigestSentences(text)
	var out strings.Builder
	for _, sentence := range sentences {
		sentence = strings.TrimSpace(sentence)
		if sentence == "" {
			continue
		}
		candidate := strings.TrimSpace(out.String() + sentence)
		if utf8.RuneCountInString(candidate) > jiafangDigestMaxRunes {
			break
		}
		out.WriteString(sentence)
		if utf8.RuneCountInString(out.String()) >= 22 {
			break
		}
	}
	result := strings.TrimSpace(out.String())
	if result == "" {
		result = text
	}
	result = truncateRunes(result, jiafangDigestMaxRunes)
	if !strings.HasSuffix(result, "。") && !strings.HasSuffix(result, "！") && !strings.HasSuffix(result, "？") && !strings.HasSuffix(result, ".") {
		result += "。"
	}
	return result
}

func splitDigestSentences(text string) []string {
	var parts []string
	start := 0
	for i, r := range text {
		if r == '。' || r == '！' || r == '？' || r == ';' || r == '；' {
			parts = append(parts, text[start:i+utf8.RuneLen(r)])
			start = i + utf8.RuneLen(r)
		}
	}
	if start < len(text) {
		parts = append(parts, text[start:])
	}
	return parts
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	// 优先在逗号/顿号/分号处收尾，避免截断半句话
	for i := max - 1; i >= 20; i-- {
		switch runes[i] {
		case '，', '、', '；', '：', ',', ';':
			return string(runes[:i]) + "。"
		}
	}
	return string(runes[:max])
}

func stripHTMLTags(s string) string {
	var sb strings.Builder
	inTag := false
	for _, r := range s {
		if r == '<' {
			inTag = true
			continue
		}
		if r == '>' {
			inTag = false
			continue
		}
		if !inTag {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}
