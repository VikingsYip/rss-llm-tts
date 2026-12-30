package services

import (
	"encoding/json"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/raciel/rss-llm-tts/internal/models"
	"github.com/rs/zerolog/log"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"gorm.io/gorm"
)

// JiafangService 甲方视觉服务：每日选题报告 + 公众号草稿推送
type JiafangService struct {
	db         *gorm.DB
	llm        *LLMService
	imageLLM   *ImageLLMService
	wechat     *WeChatMPService
	uploadPath string
}

func NewJiafangService(db *gorm.DB, llm *LLMService, wechat *WeChatMPService, uploadPath string) *JiafangService {
	return &JiafangService{
		db:         db,
		llm:        llm,
		imageLLM:   NewImageLLMService(db),
		wechat:     wechat,
		uploadPath: uploadPath,
	}
}

// TopicItem 选题报告条目
type TopicItem struct {
	Index           int      `json:"index"`
	NewsID          uint     `json:"newsId"`
	SourceTitle     string   `json:"sourceTitle"`
	Source          string   `json:"source"`
	URL             string   `json:"url"`
	Suitable        bool     `json:"suitable"`
	Reason          string   `json:"reason"`          // 判断理由（不适合时说明排除原因）
	Summary         string   `json:"summary"`         // 核心摘要
	Angle           string   `json:"angle"`           // 甲方切入角度
	CandidateTitles []string `json:"candidateTitles"` // 3-5 个候选标题
	Priority        string   `json:"priority"`        // S+ / S / A+ / A / B
	Form            string   `json:"form"`            // 公众号长文 / 单人口播 / 对话稿
}

// priorityRank 优先级排序值，越大越优先
func priorityRank(p string) int {
	switch strings.ToUpper(strings.TrimSpace(p)) {
	case "S+":
		return 5
	case "S":
		return 4
	case "A+":
		return 3
	case "A":
		return 2
	case "B":
		return 1
	default:
		return 0
	}
}

// stripJSONFence 去除 markdown 代码块包裹，截取 JSON 主体
func stripJSONFence(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		if i := strings.Index(s, "\n"); i >= 0 {
			s = s[i+1:]
		}
		s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "```"))
		lower := strings.ToLower(s)
		if strings.HasPrefix(lower, "json") {
			s = strings.TrimSpace(s[4:])
		}
	}
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start >= 0 && end > start {
		return s[start : end+1]
	}
	return s
}

// GetCandidates 获取选题窗口内的候选文章（收藏、未忽略、未推送过）
func (s *JiafangService) GetCandidates(hours int, includePushed bool) ([]models.News, map[uint]bool, error) {
	if hours <= 0 {
		hours = 24
	}
	since := time.Now().Add(-time.Duration(hours) * time.Hour)

	var news []models.News
	err := s.db.Where("isFavorite = ? AND isIgnored = ? AND createdAt >= ?", true, false, since).
		Order("createdAt DESC").
		Find(&news).Error
	if err != nil {
		return nil, nil, fmt.Errorf("查询收藏文章失败: %v", err)
	}

	// 已推送过的文章
	pushedSet := make(map[uint]bool)
	var logs []models.JiafangPushLog
	s.db.Find(&logs)
	for _, l := range logs {
		pushedSet[l.NewsID] = true
	}

	if !includePushed {
		filtered := make([]models.News, 0, len(news))
		for _, n := range news {
			if !pushedSet[n.ID] {
				filtered = append(filtered, n)
			}
		}
		news = filtered
	}

	log.Info().Int("candidates", len(news)).Int("hours", hours).Msg("甲方视觉：获取候选文章")
	return news, pushedSet, nil
}

// ListReports 历史选题报告列表（按日期/创建时间倒序）
func (s *JiafangService) ListReports(limit int) ([]models.JiafangReport, error) {
	var reports []models.JiafangReport
	if err := s.db.Order("createdAt DESC").Limit(limit).Find(&reports).Error; err != nil {
		return nil, fmt.Errorf("查询选题报告失败: %v", err)
	}
	return reports, nil
}

// GetReport 获取单个选题报告（含条目明细）
func (s *JiafangService) GetReport(id uint) (*models.JiafangReport, error) {
	var report models.JiafangReport
	if err := s.db.First(&report, id).Error; err != nil {
		return nil, fmt.Errorf("选题报告不存在: %v", err)
	}
	return &report, nil
}

// GenerateReport 生成每日选题报告
func (s *JiafangService) GenerateReport(newsIDs []uint, hours int) (*models.JiafangReport, error) {
	now := time.Now()
	dateStr := now.Format("2006-01-02")

	var articles []models.News
	if len(newsIDs) > 0 {
		// 用户指定了文章
		if err := s.db.Where("id IN ?", newsIDs).Find(&articles).Error; err != nil {
			return nil, fmt.Errorf("查询指定文章失败: %v", err)
		}
	} else {
		got, _, err := s.GetCandidates(hours, false)
		if err != nil {
			return nil, err
		}
		articles = got
	}

	if len(articles) == 0 {
		return nil, fmt.Errorf("选题窗口内没有可用的收藏文章（已收藏、未忽略、未推送过）")
	}

	// 构建素材文本
	materials := buildJiafangMaterials(articles)

	prompt := fmt.Sprintf(`你是"甲方视觉"公众号的选题编辑。以下是用户最近 %d 小时内收藏的候选文章，请逐篇按"甲方视觉"内容标准筛选，输出每日选题报告。

## 甲方视觉内容标准
1. 固定视角：主持人叶总；嘉宾庞总（制造业：工厂/供应链/设备/质量/成本/交付/组织执行）、坚少（地产：空间/资产/物业/营销/客户经营/现金流/存量运营）。一切讨论都要回到"这对甲方意味着什么"。
2. 角度框架（选最贴合的）：
   - 甲方-承包商权力框架：模型定价/API成本/开源vs闭源/供应商锁定。核心判断：不是"哪个模型强"，是"谁有议价权"。
   - 道法术器战略框架：道（方向）→法（选场景）→术（闭环能力）→器（工具）。金句："四层都想做、四层都不透，是甲方最容易犯的错误"。
   - AI学徒期框架：AI省掉新人，也可能省掉未来专家。金句："老板不能只算省了多少人，还要算三年后谁来懂业务"。
   - 企业记忆框架：企业最值钱的数据在群聊里，不在数据库里。
   - 战略窗口期框架：窗口开了多久，什么时候关闭。
   - AI旧账到期框架：数据债/流程债/责任债同时到期。金句："AI没有让企业变乱，只是让旧账同时到期"。
   - Agent行为约束框架：行为边界/审批刹车/回滚机制/责任链。金句："没有刹车的Agent，不是工具，是定时炸弹"。
   - 新员工框架：买的不是工具，是能过数据安全/权限边界/交付质量三道门槛的"新员工"。
3. 传播普适性规则：技术是"由头"，人是"落点"。追问：制造业老板、地产老板、HR、行政——至少有一类人会想转发吗？只对CIO有吸引力的题，把切口从技术概念下移到人的处境（例如"Agent权限边界"改成"AI能干活了，但谁签字、谁背锅"）。
4. 优先级：S+/S＝已验证强传播角度（有金句、有三刀结构、有记忆点）；A+/A＝有效角度；B＝需深挖。宁可给B，不要为了凑数拔高优先级。
5. 形态判断：模型定价/开源/议价权→公众号长文强；战略规划/道法术器→对话稿强；AI替代人力/人才断层→对话稿强；企业记忆→对话稿强；AI旧账/数据债→公众号长文强；桌面AI/权限/Agent→对话稿强；情绪强、事实少、适合短传播→单人口播（叶总）。
6. 过滤：纯八卦、娱乐新闻、无甲方落地价值的文章，suitable=false 并写明排除理由。

## 候选文章（共 %d 篇）
%s

## 输出要求
只输出如下JSON，不要任何其他文字。每篇候选文章对应一个条目，suitable=false 的条目也要输出（summary/angle/candidateTitles 留空即可）：
{
  "items": [
    {
      "materialIndex": 1,
      "suitable": true,
      "reason": "一句话判断，说明为什么适合/不适合",
      "summary": "文章核心摘要，3-5句",
      "angle": "甲方视觉切入角度，1-2句，尽量带核心判断或金句",
      "candidateTitles": ["候选标题1", "候选标题2", "候选标题3"],
      "priority": "S+",
      "form": "公众号长文"
    }
  ]
}`, hours, len(articles), materials)

	systemPrompt := `你是"甲方视觉"公众号的选题编辑，擅长从行业新闻中提炼甲方落地视角的选题。你只做选题判断和标题打磨，输出严格遵循用户要求的JSON格式，不添加解释。`

	result, err := s.llm.callLLMAPIWithSystem(systemPrompt, prompt)
	if err != nil {
		return nil, fmt.Errorf("LLM选题报告生成失败: %v", err)
	}

	var parsed struct {
		Items []struct {
			MaterialIndex   int      `json:"materialIndex"`
			Suitable        bool     `json:"suitable"`
			Reason          string   `json:"reason"`
			Summary         string   `json:"summary"`
			Angle           string   `json:"angle"`
			CandidateTitles []string `json:"candidateTitles"`
			Priority        string   `json:"priority"`
			Form            string   `json:"form"`
		} `json:"items"`
	}
	if err := parseJSONLoose(result, &parsed); err != nil {
		return nil, fmt.Errorf("解析选题报告JSON失败: %v", err)
	}

	// 组装条目（服务端回填 NewsID/来源信息/序号）
	items := make([]TopicItem, 0, len(parsed.Items))
	for _, it := range parsed.Items {
		if it.MaterialIndex < 1 || it.MaterialIndex > len(articles) {
			continue
		}
		a := articles[it.MaterialIndex-1]
		items = append(items, TopicItem{
			Index:           len(items) + 1,
			NewsID:          a.ID,
			SourceTitle:     a.Title,
			Source:          a.SourceName,
			URL:             a.Link,
			Suitable:        it.Suitable,
			Reason:          it.Reason,
			Summary:         it.Summary,
			Angle:           it.Angle,
			CandidateTitles: it.CandidateTitles,
			Priority:        it.Priority,
			Form:            it.Form,
		})
	}

	contentJSON, _ := json.Marshal(items)

	report := &models.JiafangReport{
		Date:       dateStr,
		Hours:      hours,
		NewsCount:  len(articles),
		ItemsCount: len(items),
		Status:     "completed",
		Content:    string(contentJSON),
	}
	if err := s.db.Create(report).Error; err != nil {
		return nil, fmt.Errorf("保存选题报告失败: %v", err)
	}

	log.Info().Uint("id", report.ID).Int("items", len(items)).Msg("甲方视觉：每日选题报告已生成")
	return report, nil
}

// buildJiafangMaterials 构建选题素材文本
func buildJiafangMaterials(articles []models.News) string {
	var sb strings.Builder
	for i, a := range articles {
		sb.WriteString(fmt.Sprintf("【素材%d】\n", i+1))
		sb.WriteString(fmt.Sprintf("标题: %s\n", a.Title))
		sb.WriteString(fmt.Sprintf("来源: %s\n", a.SourceName))
		sb.WriteString(fmt.Sprintf("链接: %s\n", a.Link))
		sb.WriteString(fmt.Sprintf("发布时间: %s\n", a.PublishedAt.Format("2006-01-02 15:04")))
		content := a.Content
		if content == "" {
			content = a.Summary
		}
		runes := []rune(content)
		if len(runes) > 800 {
			content = string(runes[:800])
		}
		if content != "" {
			sb.WriteString(fmt.Sprintf("内容: %s\n", content))
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

// PublishItem 按选题报告条目生成成稿并推送到公众号草稿箱
// form 可覆盖报告中的形态判断：公众号长文 / 单人口播 / 对话稿
func (s *JiafangService) PublishItem(reportID uint, index int, form string) (string, uint, error) {
	var report models.JiafangReport
	if err := s.db.First(&report, reportID).Error; err != nil {
		return "", 0, fmt.Errorf("选题报告不存在: %v", err)
	}

	var items []TopicItem
	if err := json.Unmarshal([]byte(report.Content), &items); err != nil {
		return "", 0, fmt.Errorf("解析选题报告失败: %v", err)
	}

	var item *TopicItem
	for i := range items {
		if items[i].Index == index {
			item = &items[i]
			break
		}
	}
	if item == nil {
		return "", 0, fmt.Errorf("报告中没有第 %d 条", index)
	}
	if !item.Suitable {
		return "", 0, fmt.Errorf("第 %d 条被判定为不适合甲方视觉（%s），不能推送", index, item.Reason)
	}

	if form == "" {
		form = item.Form
	}
	if form == "" {
		form = "对话稿"
	}

	// 取原文信息（链接/来源/发布时间）
	var news models.News
	s.db.First(&news, item.NewsID)

	var title string
	var htmlContent string
	var digest string
	var dialogueID uint

	switch form {
	case "公众号长文":
		art, err := s.generateArticle(item, &news)
		if err != nil {
			return "", 0, err
		}
		title, htmlContent, digest = art.Title, art.HTML, art.Digest
	case "单人口播":
		mono, err := s.generateMonologue(item, &news)
		if err != nil {
			return "", 0, err
		}
		title = mono.Title
		digest = mono.Text
		htmlContent = buildMonologueHTML(mono.Title, mono.Text, &news)
	default: // 对话稿
		dlg, err := s.generateDialogue(item, &news)
		if err != nil {
			return "", 0, err
		}
		title = dlg.Title
		htmlContent = buildJiafangDialogueHTML(dlg.Title, dlg.Rounds, &news)
		digest = deriveDigest(htmlContent)
		// 保存对话到 dialogues 表
		contentJSON, _ := json.Marshal(dlg.Rounds)
		newsIDs := fmt.Sprintf("[%d]", item.NewsID)
		dialogue := &models.Dialogue{
			Title:        title,
			DialogueType: "jiafang",
			Character1:   "叶总",
			Character2:   "庞总/坚少",
			Status:       "completed",
			Rounds:       len(dlg.Rounds),
			NewsCount:    1,
			Content:      string(contentJSON),
			NewsIDs:      newsIDs,
			IsActive:     true,
		}
		if err := s.db.Create(dialogue).Error; err == nil {
			dialogueID = dialogue.ID
		}
	}

	// 按「甲方视觉」技能规范统一摘要与品牌介绍声明（须在插入文中图/品牌声明前提取摘要）
	digest = normalizeJiafangDigest(digest, htmlContent, title)
	htmlContent = ensureJiafangBrandFooter(htmlContent)

	// 文中两张图：引用系统设置中的图片生成模型，生成后上传微信正文图床
	// 图片模型未配置或调用失败时降级为无图正文，不阻断推文推送
	inlineURLs, inlineErr := s.generateInlineImageURLs(item, title)
	if inlineErr != nil {
		log.Warn().Err(inlineErr).Str("title", title).Msg("甲方视觉：文中图生成失败，已降级为无图正文")
	} else if len(inlineURLs) > 0 {
		htmlContent = insertInlineImagesIntoHTML(htmlContent, inlineURLs)
		log.Info().Int("count", len(inlineURLs)).Str("title", title).Msg("甲方视觉：文中图已插入推文正文")
	}

	// 生成封面图
	coverDir := filepath.Join(s.uploadPath, "covers")
	if err := os.MkdirAll(coverDir, 0755); err != nil {
		return "", 0, fmt.Errorf("创建封面目录失败: %v", err)
	}
	coverPath := filepath.Join(coverDir, fmt.Sprintf("jiafang_cover_%d.png", time.Now().Unix()))
	if err := generateJiafangCover(coverPath, title); err != nil {
		return "", 0, fmt.Errorf("生成封面图失败: %v", err)
	}

	// 上传封面 → 创建草稿（技能包发布流程）
	thumbMediaID, err := s.wechat.UploadImage(coverPath)
	if err != nil {
		return "", dialogueID, fmt.Errorf("上传封面失败: %v", err)
	}

	mediaID, err := s.wechat.CreateDraft(title, "甲方视觉", digest, htmlContent, thumbMediaID, news.Link, false)
	if err != nil {
		return "", dialogueID, fmt.Errorf("创建草稿失败: %v", err)
	}

	// 记录推送日志（下次选题时自动排除这篇）
	pushLog := models.JiafangPushLog{
		NewsID:      item.NewsID,
		ReportID:    reportID,
		DialogueID:  dialogueID,
		Title:       title,
		SourceTitle: item.SourceTitle,
		Digest:      digest,
		Content:     htmlContent,
		MediaID:     mediaID,
		Form:        form,
		PushedAt:    time.Now(),
	}
	if err := s.db.Create(&pushLog).Error; err != nil {
		log.Warn().Err(err).Msg("甲方视觉：写推送日志失败（不影响发布结果）")
	}

	log.Info().Str("title", title).Str("media_id", mediaID).Str("form", form).Msg("甲方视觉：成稿已推送到公众号草稿箱")
	return mediaID, dialogueID, nil
}

// generateDialogue 生成甲方视觉评论对话稿（叶总主持，庞总/坚少嘉宾）
func (s *JiafangService) generateDialogue(item *TopicItem, news *models.News) (*JiafangDialogueResult, error) {
	prompt := fmt.Sprintf(`请基于以下文章素材，写一篇"甲方视觉"评论对话稿。

## 固定角色
- 叶总：主持人。负责开场、定调、追问、制造张力、阶段性总结、收尾。把新闻变成甲方问题。
- 庞总：制造业嘉宾。视角偏工厂、供应链、设备、质量、成本、交付、组织执行。重视可落地、ROI、流程改造。
- 坚少：房地产业嘉宾。视角偏地产、空间、资产、物业、营销、客户经营、现金流、存量运营。关注周期压力、组织惯性、老板决策。

## 选题信息
- 文章标题：%s
- 来源：%s
- 甲方切入角度：%s
- 核心摘要：%s

## 结构要求（必须包含）
1. 叶总开场：交代今天聊什么，给出一个有判断的切口
2. 背景铺垫：2-4轮，挑关键事实讲清楚，不要复述原文
3. 核心争议：庞总和坚少必须出现至少2次真实观点分歧（来自行业处境，不是为了吵架而吵架），叶总点破分歧
4. 深度拆解：至少3个层次（商业逻辑、组织/流程、数据/技术/执行），每层要有行业现场感
5. 阶段性总结：叶总收束争论，要有判断，不做和稀泥
6. 收尾：叶总给甲方一个可执行判断，有记忆点、有态度

## 语言要求
- 自然中文广播口吻，口语化、有态度、直接
- 允许温和反驳："这个我不完全同意""你这个说法在制造业成立，但地产不一定"
- 用词落地："算账""跑通""接得上""现场""老板会问""最后谁负责"
- 避免AI腔："随着……发展""赋能""闭环""抓手""底层逻辑"
- 避免空话："AI是大势所趋""未来可期""仁者见仁"

## 输出格式
只输出如下JSON，不要其他文字。共12-16轮，每轮120字以上，交替发言，首轮由叶总开场：
{
  "title": "甲方视觉评论对话稿｜主题",
  "rounds": [
    {"speaker": "叶总", "text": "..."},
    {"speaker": "庞总", "text": "..."}
  ]
}`, item.SourceTitle, item.Source, item.Angle, item.Summary)

	systemPrompt := `你是"甲方视觉"评论对话稿的写手，擅长写中文商业直播/播客风格的三人评论对话。你输出严格遵循用户要求的JSON格式。`

	result, err := s.llm.callLLMAPIWithSystem(systemPrompt, prompt)
	if err != nil {
		return nil, fmt.Errorf("生成对话稿失败: %v", err)
	}

	var dlg JiafangDialogueResult
	if err := parseJSONLoose(result, &dlg); err != nil {
		return nil, fmt.Errorf("解析对话稿JSON失败: %v", err)
	}
	if len(dlg.Rounds) < 4 {
		return nil, fmt.Errorf("对话稿轮次过少（%d轮），请重试", len(dlg.Rounds))
	}
	return &dlg, nil
}

// generateArticle 生成公众号文章体成稿
func (s *JiafangService) generateArticle(item *TopicItem, news *models.News) (*JiafangArticleResult, error) {
	prompt := fmt.Sprintf(`请把以下选题改写成一篇"甲方视觉"公众号文章（文章体，不是对话稿），并输出可直接发布到公众号草稿箱的HTML。

## 选题信息
- 文章标题：%s
- 来源：%s
- 甲方切入角度：%s
- 核心摘要：%s
- 候选标题（可择优或再打磨）：%s

## 文章结构（公众号文章体）
1. 标题：狠一点、有商业后果感，不要中性报告腔
2. 灰色来源行：来源 + 日期
3. 蓝色导语卡片：一段导语，点出"这对甲方意味着什么"
4. "先说结论"块：1-3条核心判断
5. 若干 <h2> 小节：商业逻辑 / 组织与流程 / 落地路径，短段落、手机端友好
6. 收尾金句：一句有记忆点的判断
7. 不要自行生成品牌页脚，系统会在文末自动追加标准「关于「甲方视觉」公众号」品牌介绍声明

## 排版要求
- 只用内联样式（公众号不支持样式表）
- 小节标题用 <h2> 加底部细分隔线
- 关键判断用深色/金色强调卡片（圆角、内边距）
- 段落短，避免大段文字
- 禁止"赋能""闭环""抓手""随着……发展"等AI腔
- HTML 正文中的引号统一用中文引号「」或“”，禁止出现未转义的英文双引号，以免破坏 JSON 格式

## 摘要规范
%s

## 输出格式
只输出如下JSON，不要其他文字：
{
  "title": "最终标题",
  "digest": "一句话摘要，40字以内",
  "html": "<section>...</section>"
}`, item.SourceTitle, item.Source, item.Angle, item.Summary, strings.Join(item.CandidateTitles, " / "), jiafangDigestGuide)

	systemPrompt := `你是"甲方视觉"公众号的文章写手，擅长把行业新闻改写成有甲方落地判断的公众号长文。你输出严格遵循用户要求的JSON格式，html字段是完整的内联样式HTML。`

	result, err := s.llm.callLLMAPIWithSystem(systemPrompt, prompt)
	if err != nil {
		return nil, fmt.Errorf("生成公众号长文失败: %v", err)
	}

	var art JiafangArticleResult
	if err := parseJSONLoose(result, &art); err != nil {
		return nil, fmt.Errorf("解析公众号长文JSON失败: %v", err)
	}
	if art.HTML == "" {
		return nil, fmt.Errorf("公众号长文HTML为空")
	}
	return &art, nil
}

// generateMonologue 生成叶总单人口播稿
func (s *JiafangService) generateMonologue(item *TopicItem, news *models.News) (*JiafangMonologueResult, error) {
	prompt := fmt.Sprintf(`请以叶总一个人的口吻，把以下选题写成一段口播稿（适合短视频/直播口播，不是对话稿）。

## 选题信息
- 文章标题：%s
- 甲方切入角度：%s
- 核心摘要：%s

## 要求
- 一个清晰的开场判断
- 一层解释为什么这条新闻重要
- 一个商业/行业含义
- 一句收尾判断，适合视频结尾
- 短口语段落，有态度，避免AI腔和空话

## 输出格式
只输出如下JSON，不要其他文字：
{
  "title": "口播稿标题",
  "text": "口播稿正文，段落用\\n\\n分隔"
}`, item.SourceTitle, item.Angle, item.Summary)

	systemPrompt := `你是"甲方视觉"的口播稿写手，叶总一人出镜，风格直接、有判断、口语化。你输出严格遵循用户要求的JSON格式。`

	result, err := s.llm.callLLMAPIWithSystem(systemPrompt, prompt)
	if err != nil {
		return nil, fmt.Errorf("生成口播稿失败: %v", err)
	}

	var mono JiafangMonologueResult
	if err := parseJSONLoose(result, &mono); err != nil {
		return nil, fmt.Errorf("解析口播稿JSON失败: %v", err)
	}
	if mono.Text == "" {
		return nil, fmt.Errorf("口播稿正文为空")
	}
	return &mono, nil
}

// JiafangDialogueResult 对话稿结果
type JiafangDialogueResult struct {
	Title  string  `json:"title"`
	Rounds []Round `json:"rounds"`
}

// JiafangArticleResult 公众号文章结果
type JiafangArticleResult struct {
	Title  string `json:"title"`
	Digest string `json:"digest"`
	HTML   string `json:"html"`
}

// JiafangMonologueResult 口播稿结果
type JiafangMonologueResult struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// generateInlineImageURLs 使用系统设置中的图片生成模型生成两张文中图，并上传微信正文图床
func (s *JiafangService) generateInlineImageURLs(item *TopicItem, title string) ([]string, error) {
	cfg, err := s.imageLLM.LoadConfig()
	if err != nil {
		return nil, err
	}
	if cfg.APIURL == "" || cfg.Model == "" {
		log.Info().Msg("甲方视觉：未配置图片生成模型，跳过文中图")
		return nil, nil
	}

	angle := item.Angle
	if angle == "" {
		angle = title
	}
	summary := []rune(item.Summary)
	if len(summary) > 260 {
		summary = append(summary[:260], []rune("...")...)
	}

	prompts := []string{
		fmt.Sprintf(`"甲方视觉"公众号商业评论信息图，深蓝(#10203a)与金色(#c9a84c)品牌配色，横版构图，简洁现代、无人物肖像、无水印、无杂乱装饰。主题：争议焦点对照。文章标题：%s。甲方切入角度：%s。用左右两栏对照呈现"行业热闹"与"甲方要算的账"，少量中文关键词，留白充足，文字大而清晰，不要长段落。`, title, angle),
		fmt.Sprintf(`"甲方视觉"公众号商业评论信息图，深蓝(#10203a)与金色(#c9a84c)品牌配色，横版构图，简洁现代、无人物肖像、无水印、无杂乱装饰。主题：甲方落地路径。文章标题：%s。核心背景：%s。用三步流程箭头呈现"商业逻辑 → 组织与流程 → 谁负责执行"，少量中文关键词，留白充足，文字大而清晰，不要长段落。`, title, string(summary)),
	}

	inlineDir := filepath.Join(s.uploadPath, "inline")
	if err := os.MkdirAll(inlineDir, 0755); err != nil {
		return nil, fmt.Errorf("创建文中图目录失败: %v", err)
	}

	urls := make([]string, 0, len(prompts))
	for i, prompt := range prompts {
		imgData, ext, err := s.imageLLM.GenerateImage(cfg, prompt, "1024x1024")
		if err != nil {
			return nil, fmt.Errorf("第 %d 张文中图生成失败（模型 %s，地址 %s）: %v", i+1, cfg.Model, cfg.APIURL, err)
		}
		localPath := filepath.Join(inlineDir, fmt.Sprintf("jiafang_inline_%d_%d.%s", time.Now().Unix(), i+1, ext))
		if err := os.WriteFile(localPath, imgData, 0644); err != nil {
			log.Warn().Err(err).Str("path", localPath).Msg("甲方视觉：文中图本地留档失败")
		}
		imgURL, err := s.wechat.UploadContentImage(imgData, ext)
		if err != nil {
			return nil, fmt.Errorf("第 %d 张文中图上传微信图床失败: %v", i+1, err)
		}
		urls = append(urls, imgURL)
	}
	return urls, nil
}

// insertInlineImagesIntoHTML 把文中图均匀插入正文（约 20% 与 60% 处），不破坏既有排版
func insertInlineImagesIntoHTML(content string, urls []string) string {
	if len(urls) == 0 {
		return content
	}
	positions := make([]int, 0, 32)
	for _, tag := range []string{"</p>", "</div>"} {
		offset := 0
		for {
			idx := strings.Index(content[offset:], tag)
			if idx < 0 {
				break
			}
			positions = append(positions, offset+idx+len(tag))
			offset += idx + len(tag)
		}
	}
	sort.Ints(positions)
	// 去重
	unique := positions[:0]
	for _, p := range positions {
		if len(unique) == 0 || p > unique[len(unique)-1] {
			unique = append(unique, p)
		}
	}
	positions = unique

	ratios := []float64{0.2, 0.6}
	for i := len(urls) - 1; i >= 0; i-- {
		ratio := 0.6
		if i < len(ratios) {
			ratio = ratios[i]
		}
		snippet := fmt.Sprintf(`<p style="text-align:center;margin:22px 0;"><img src="%s" style="max-width:100%%;height:auto;border-radius:8px;"/></p>`, html.EscapeString(urls[i]))
		if len(positions) == 0 {
			if idx := strings.LastIndex(content, "</section>"); idx >= 0 {
				content = content[:idx] + snippet + content[idx:]
			} else {
				content += snippet
			}
			continue
		}
		pos := positions[int(float64(len(positions)-1)*ratio)]
		content = content[:pos] + snippet + content[pos:]
	}
	return content
}

// buildJiafangDialogueHTML 对话稿转公众号HTML（甲方视觉风格卡片）
func buildJiafangDialogueHTML(title string, rounds []Round, news *models.News) string {
	var sb strings.Builder
	sb.WriteString(`<section style="font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;">`)

	// 品牌眉
	sb.WriteString(`<p style="color:#c9a84c;font-size:13px;letter-spacing:2px;margin:0 0 6px 0;">甲方视觉 · 评论对话稿</p>`)
	// 标题
	sb.WriteString(fmt.Sprintf(`<h2 style="font-size:20px;color:#222;margin:0 0 8px 0;">%s</h2>`, html.EscapeString(title)))
	// 灰色来源行
	if news != nil && news.SourceName != "" {
		sb.WriteString(fmt.Sprintf(`<p style="color:#999;font-size:13px;margin:0 0 16px 0;">来源：%s ｜ %s</p>`,
			html.EscapeString(news.SourceName), news.PublishedAt.Format("2006-01-02")))
	}

	for _, r := range rounds {
		bg, border, color := "#f7f7f7", "#dddddd", "#555555"
		switch {
		case strings.Contains(r.Speaker, "叶"):
			bg, border, color = "#eaf3fc", "#1e6bb8", "#1e6bb8"
		case strings.Contains(r.Speaker, "庞"):
			bg, border, color = "#eaf8ee", "#27ae60", "#27ae60"
		case strings.Contains(r.Speaker, "坚"):
			bg, border, color = "#fdf3e6", "#d97a26", "#d97a26"
		}
		sb.WriteString(fmt.Sprintf(
			`<div style="background:%s;border-left:4px solid %s;border-radius:8px;padding:14px 16px;margin:10px 0;">`+
				`<strong style="color:%s;font-size:14px;">%s</strong>`+
				`<p style="margin:8px 0 0 0;line-height:1.7;color:#333;font-size:15px;">%s</p>`+
				`</div>`,
			bg, border, color, html.EscapeString(r.Speaker), html.EscapeString(r.Text)))
	}

	// 品牌介绍声明（甲方视觉技能标准页脚，每篇必加）
	sb.WriteString(jiafangBrandFooterHTML)
	sb.WriteString(`</section>`)
	return sb.String()
}

// buildMonologueHTML 口播稿转公众号HTML
func buildMonologueHTML(title, text string, news *models.News) string {
	var sb strings.Builder
	sb.WriteString(`<section style="font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',sans-serif;">`)
	sb.WriteString(`<p style="color:#c9a84c;font-size:13px;letter-spacing:2px;margin:0 0 6px 0;">甲方视觉 · 叶总口播</p>`)
	sb.WriteString(fmt.Sprintf(`<h2 style="font-size:20px;color:#222;margin:0 0 8px 0;">%s</h2>`, html.EscapeString(title)))
	if news != nil && news.SourceName != "" {
		sb.WriteString(fmt.Sprintf(`<p style="color:#999;font-size:13px;margin:0 0 16px 0;">来源：%s ｜ %s</p>`,
			html.EscapeString(news.SourceName), news.PublishedAt.Format("2006-01-02")))
	}
	for _, para := range strings.Split(text, "\n") {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		sb.WriteString(fmt.Sprintf(`<p style="margin:10px 0;line-height:1.8;color:#333;font-size:15px;">%s</p>`, html.EscapeString(para)))
	}
	sb.WriteString(jiafangBrandFooterHTML)
	sb.WriteString(`</section>`)
	return sb.String()
}

// loadChineseFont 加载中文字体（Linux 优先使用已安装的黑体，Windows 兼容黑体/雅黑），用于封面中文标题渲染
func loadChineseFont(size float64) (font.Face, bool) {
	candidates := []string{
		`/usr/share/fonts/truetype/custom/simhei.ttf`,
		`/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc`,
		`/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc`,
		`C:\Windows\Fonts\simhei.ttf`,
		`C:\Windows\Fonts\msyh.ttc`,
		`C:\Windows\Fonts\msyhbd.ttc`,
	}
	for _, p := range candidates {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		parsed, err := opentype.Parse(data)
		if err != nil {
			continue
		}
		face, err := opentype.NewFace(parsed, &opentype.FaceOptions{
			Size:    size,
			DPI:     72,
			Hinting: font.HintingFull,
		})
		if err == nil {
			return face, true
		}
	}
	return nil, false
}

// wrapCoverText 按像素宽度把标题折行，最多 maxLines 行，超出以省略号结尾
func wrapCoverText(text string, face font.Face, maxWidth int, maxLines int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	runes := []rune(text)
	lines := make([]string, 0, maxLines)
	cur := ""
	curWidth := 0
	for _, r := range runes {
		w := font.MeasureString(face, string(r)).Ceil()
		if curWidth+w > maxWidth && cur != "" {
			if len(lines) == maxLines-1 {
				// 最后一行截断并加省略号
				for len([]rune(cur)) > 1 && font.MeasureString(face, cur+"…").Ceil() > maxWidth {
					cr := []rune(cur)
					cur = string(cr[:len(cr)-1])
				}
				return append(lines, cur+"…")
			}
			lines = append(lines, cur)
			cur = ""
			curWidth = 0
		}
		cur += string(r)
		curWidth += w
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	return lines
}

func drawCoverText(img *image.RGBA, text string, x, y int, col color.RGBA, face font.Face) {
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(col),
		Face: face,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(text)
}

// generateJiafangCover 生成甲方视觉封面图（纯 Go，系统中文字体渲染，无乱码）
func generateJiafangCover(path, title string) error {
	w, h := 900, 383 // 2.35:1，微信封面推荐比例
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	gold := color.RGBA{201, 168, 76, 255}
	white := color.RGBA{245, 247, 250, 255}

	// 深蓝渐变背景
	for y := 0; y < h; y++ {
		t := float64(y) / float64(h)
		r := uint8(16 + int(12*t))
		g := uint8(28 + int(16*t))
		b := uint8(58 + int(36*t))
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{r, g, b, 255})
		}
	}

	// 装饰：金色竖条、右下角渐变圆、底部细线
	for x := w - 108; x < w - 68; x++ {
		for y := 44; y < 124; y++ {
			img.Set(x, y, gold)
		}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx, dy := float64(x-(w-110)), float64(y-(h-40))
			dist := math.Sqrt(dx*dx + dy*dy)
			if dist < 150 && dist > 128 {
				img.Set(x, y, color.RGBA{48, 56, 78, 255})
			}
		}
	}
	for x := 48; x < w-48; x++ {
		img.Set(x, h-24, color.RGBA{255, 255, 255, 55})
	}
	for x := 48; x < 210; x++ {
		for y := h-54; y < h-47; y++ {
			img.Set(x, y, gold)
		}
	}

	// 中文标题渲染：字体缺失时降级为纯色封面，不影响推送
	brandFace, ok := loadChineseFont(26)
	if !ok {
		log.Warn().Msg("甲方视觉：未找到系统中文字体，封面降级为无文字底图")
	} else {
		defer brandFace.Close()
		labelFace, ok2 := loadChineseFont(14)
		titleFace, ok3 := loadChineseFont(36)
		sloganFace, ok4 := loadChineseFont(17)
		if ok2 && ok3 && ok4 {
			defer labelFace.Close()
			defer titleFace.Close()
			defer sloganFace.Close()

			drawCoverText(img, "甲方视觉", 48, 74, gold, brandFace)
			drawCoverText(img, "JIAFANG VISION", 49, 98, color.RGBA{201, 168, 76, 180}, labelFace)

			lines := wrapCoverText(title, titleFace, w-220, 2)
			baseY := 192
			for i, line := range lines {
				drawCoverText(img, line, 48, baseY+i*52, white, titleFace)
			}
			drawCoverText(img, "不看热闹，看落地", 48, h-62, gold, sloganFace)
		} else {
			log.Warn().Msg("甲方视觉：部分字号字体加载失败，封面降级为无文字底图")
		}
	}

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

// RepairDraftCover 重新生成带中文标题的封面，上传到微信素材库并更新已推送草稿的封面
func (s *JiafangService) RepairDraftCover(mediaID, title string) (string, error) {
	// 先确认中文字体可用，避免再次生成无文字底图
	face, ok := loadChineseFont(36)
	if !ok {
		return "", fmt.Errorf("未找到可用的中文字体，无法生成封面")
	}
	face.Close()

	coverDir := filepath.Join(s.uploadPath, "covers")
	if err := os.MkdirAll(coverDir, 0755); err != nil {
		return "", fmt.Errorf("创建封面目录失败: %v", err)
	}
	coverPath := filepath.Join(coverDir, fmt.Sprintf("jiafang_cover_fixed_%d.png", time.Now().UnixNano()))
	if err := generateJiafangCover(coverPath, title); err != nil {
		return "", fmt.Errorf("生成封面图失败: %v", err)
	}
	thumbMediaID, err := s.wechat.UploadImage(coverPath)
	if err != nil {
		return "", fmt.Errorf("上传封面失败: %v", err)
	}
	if err := s.wechat.UpdateDraftThumb(mediaID, thumbMediaID); err != nil {
		return "", fmt.Errorf("更新草稿封面失败: %v", err)
	}
	log.Info().Str("mediaId", mediaID).Str("thumbMediaId", thumbMediaID).Str("coverPath", coverPath).Msg("甲方视觉：草稿封面修复成功")
	return thumbMediaID, nil
}

// RunDaily 一键运行：生成选题报告，并按优先级自动推送成稿到公众号草稿箱
func (s *JiafangService) RunDaily(hours int, autoPublish bool, minPriority string) (*models.JiafangReport, []map[string]interface{}, error) {
	report, err := s.GenerateReport(nil, hours)
	if err != nil {
		return nil, nil, err
	}

	results := make([]map[string]interface{}, 0)
	if !autoPublish {
		return report, results, nil
	}

	if minPriority == "" {
		minPriority = "A+"
	}
	threshold := priorityRank(minPriority)

	var items []TopicItem
	json.Unmarshal([]byte(report.Content), &items)

	for _, item := range items {
		if !item.Suitable || priorityRank(item.Priority) < threshold {
			continue
		}
		mediaID, dialogueID, err := s.PublishItem(report.ID, item.Index, item.Form)
		entry := map[string]interface{}{
			"index":      item.Index,
			"title":      item.SourceTitle,
			"priority":   item.Priority,
			"form":       item.Form,
		}
		if err != nil {
			entry["error"] = err.Error()
			log.Error().Err(err).Uint("report_id", report.ID).Int("index", item.Index).Str("title", item.SourceTitle).Msg("甲方视觉：推送成稿失败")
		} else {
			entry["media_id"] = mediaID
			entry["dialogue_id"] = dialogueID
			log.Info().Uint("report_id", report.ID).Int("index", item.Index).Str("media_id", mediaID).Msg("甲方视觉：推送成稿成功")
		}
		results = append(results, entry)
	}

	return report, results, nil
}

// ListPushedArticles 列出已推送成功的公众号文章（按推送时间倒序）
func (s *JiafangService) ListPushedArticles(limit int) ([]models.JiafangPushLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var logs []models.JiafangPushLog
	err := s.db.Order("pushedAt DESC").Limit(limit).Find(&logs).Error
	return logs, err
}

// GetPushedArticle 获取单篇已推送文章（含正文）
func (s *JiafangService) GetPushedArticle(id uint) (*models.JiafangPushLog, error) {
	var entry models.JiafangPushLog
	if err := s.db.First(&entry, id).Error; err != nil {
		return nil, err
	}
	return &entry, nil
}

// SyncPushedArticleContent 从微信草稿箱按 media_id 拉取正文回填
func (s *JiafangService) SyncPushedArticleContent(id uint) (*models.JiafangPushLog, error) {
	entry, err := s.GetPushedArticle(id)
	if err != nil {
		return nil, err
	}
	if entry.MediaID == "" {
		return nil, fmt.Errorf("该记录没有 media_id，无法从微信草稿箱同步")
	}
	draft, err := s.wechat.GetDraftByMediaID(entry.MediaID)
	if err != nil {
		return nil, err
	}
	if draft.Content != "" {
		entry.Content = draft.Content
	}
	if draft.Title != "" {
		entry.Title = draft.Title
	}
	if draft.Digest != "" {
		entry.Digest = draft.Digest
	}
	if err := s.db.Save(entry).Error; err != nil {
		return nil, err
	}
	log.Info().Uint("id", entry.ID).Str("media_id", entry.MediaID).Msg("甲方视觉：已从微信草稿箱同步文章正文")
	return entry, nil
}

// SyncAllPushedArticleContents 批量同步所有缺少正文的推送记录
func (s *JiafangService) SyncAllPushedArticleContents() (int, []string, error) {
	var logs []models.JiafangPushLog
	if err := s.db.Where("content IS NULL OR content = ''").Find(&logs).Error; err != nil {
		return 0, nil, err
	}
	ok := 0
	var failures []string
	for _, l := range logs {
		if _, err := s.SyncPushedArticleContent(l.ID); err != nil {
			failures = append(failures, fmt.Sprintf("#%d %s: %v", l.ID, l.Title, err))
		} else {
			ok++
		}
	}
	return ok, failures, nil
}

// deriveDigest 从 HTML 正文提取摘要（去掉标签，取前120字符）
func deriveDigest(contentHTML string) string {
	var sb strings.Builder
	inTag := false
	for _, r := range contentHTML {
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
	text := strings.Join(strings.Fields(sb.String()), " ")
	runes := []rune(text)
	if len(runes) > 120 {
		return string(runes[:120])
	}
	return text
}
