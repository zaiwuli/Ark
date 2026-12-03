package archiver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var ErrInvalidAIJSON = errors.New("INVALID_AI_JSON")

type AIPromptExportRequest struct {
	ItemIDs      []string `json:"item_ids"`
	ReviewOnly   *bool    `json:"review_only,omitempty"`
	MaxItems     int      `json:"max_items"`
	IncludeRules *bool    `json:"include_rules,omitempty"`
	UserNote     string   `json:"user_note"`
}

type AIPromptExportResponse struct {
	Prompt            string `json:"prompt"`
	ItemCount         int    `json:"item_count"`
	RuleCategoryCount int    `json:"rule_category_count"`
	CharCount         int    `json:"char_count"`
}

type AIImportRequest struct {
	RawText             string `json:"raw_text"`
	DryRun              *bool  `json:"dry_run,omitempty"`
	ApplyRules          *bool  `json:"apply_rules,omitempty"`
	ApplyItems          *bool  `json:"apply_items,omitempty"`
	RecomputeAfterRules bool   `json:"recompute_after_rules"`
}

type AIRuleChange struct {
	Op            string   `json:"op"`
	Category      string   `json:"category"`
	TargetPath    string   `json:"target_path"`
	Mode          string   `json:"mode"`
	DefaultAction string   `json:"default_action"`
	Priority      int      `json:"priority"`
	SubFolder     string   `json:"sub_folder"`
	Values        []string `json:"values"`
}

type AIItemDiff struct {
	ItemID             string  `json:"item_id"`
	SrcPath            string  `json:"src_path"`
	CurrentCategory    string  `json:"current_category"`
	SuggestedCategory  string  `json:"suggested_category"`
	SuggestedSubBucket string  `json:"suggested_sub_bucket"`
	SuggestedName      string  `json:"suggested_name"`
	Confidence         float64 `json:"confidence"`
	Reason             string  `json:"reason"`
	Status             string  `json:"status"` // valid | blocked
	Error              string  `json:"error"`
}

type AIRuleDiff struct {
	Index   int    `json:"index"`
	Op      string `json:"op"`
	Target  string `json:"target"`
	Summary string `json:"summary"`
	Before  string `json:"before"`
	After   string `json:"after"`
	Status  string `json:"status"` // valid | blocked
	Error   string `json:"error"`
}

type AIImportResponse struct {
	DryRun           bool         `json:"dry_run"`
	Applied          bool         `json:"applied"`
	ValidItemCount   int          `json:"valid_item_count"`
	BlockedItemCount int          `json:"blocked_item_count"`
	ValidRuleCount   int          `json:"valid_rule_count"`
	BlockedRuleCount int          `json:"blocked_rule_count"`
	ItemDiffs        []AIItemDiff `json:"item_diffs"`
	RuleDiffs        []AIRuleDiff `json:"rule_diffs"`
	Recomputed       bool         `json:"recomputed"`
	Plan             *PlanSummary `json:"plan"`
	Rules            RuleConfig   `json:"rules"`
}

func (s *Service) ExportAIPrompt(ctx context.Context, planID string, req AIPromptExportRequest) (AIPromptExportResponse, error) {
	reviewOnly := req.ReviewOnly == nil || *req.ReviewOnly
	includeRules := req.IncludeRules == nil || *req.IncludeRules
	maxItems := req.MaxItems
	if maxItems <= 0 {
		maxItems = 80
	}
	if maxItems > 300 {
		maxItems = 300
	}

	rules, err := s.store.GetRules(ctx)
	if err != nil {
		rules = DefaultRuleConfig()
	}

	var selected []PlanItem
	if planID != "_rules" {
		if _, err := s.store.GetPlan(ctx, planID); err != nil {
			return AIPromptExportResponse{}, err
		}
		allItems, err := s.store.ListAllPlanItems(ctx, planID)
		if err != nil {
			return AIPromptExportResponse{}, err
		}
		idFilter := make(map[string]bool, len(req.ItemIDs))
		for _, id := range req.ItemIDs {
			idFilter[id] = true
		}
		for _, it := range allItems {
			if it.ArkLocked {
				continue
			}
			if len(idFilter) > 0 {
				if !idFilter[it.ID] {
					continue
				}
			} else if reviewOnly && !it.ReviewRequired && it.DecisionStatus != "pending_review" {
				continue
			}
			selected = append(selected, it)
			if len(selected) >= maxItems {
				break
			}
		}
	}

	var b strings.Builder
	b.WriteString("你是网盘目录整理助手，请根据以下现有规则与待确认条目，仅返回严格 JSON（不要输出多余解释）。\n")
	b.WriteString("【安全禁令】\n")
	b.WriteString("1. 严禁建议直删回收站（禁止 category 为 trash/待清理，禁止 default_action=\"trash\" 或 mode=\"junk\"）；\n")
	b.WriteString("2. 严禁在 category / target_path / sub_bucket / suggested_name 中包含 `..`、`/`、`\\` 开头或 Windows 非法字符；\n")
	b.WriteString("3. 严禁删除系统中唯一的 fallback 兜底分类。\n\n")

	if note := strings.TrimSpace(req.UserNote); note != "" {
		b.WriteString("【用户补充意图】\n")
		b.WriteString(note)
		b.WriteString("\n\n")
	}

	enabledCats := 0
	if includeRules {
		b.WriteString("【当前规则词库】\n")
		for _, c := range rules.Categories {
			if !c.Enabled {
				continue
			}
			enabledCats++
			b.WriteString(fmt.Sprintf("- 分类: %s (mode=%s, target=%s, action=%s, priority=%d",
				c.Name, c.Mode, c.TargetPath, c.DefaultAction, c.Priority))
			if len(c.Keywords) > 0 {
				b.WriteString(", keywords=" + strings.Join(c.Keywords, "/"))
			}
			if len(c.SubRules) > 0 {
				var subs []string
				for _, sr := range c.SubRules {
					subs = append(subs, sr.Folder+":"+strings.Join(sr.Keywords, ","))
				}
				b.WriteString(", sub_rules=[" + strings.Join(subs, "; ") + "]")
			}
			b.WriteString(")\n")
		}
		b.WriteString(fmt.Sprintf("- 冗余清洗前缀(strip_prefixes): %s\n", strings.Join(rules.StripPrefixes, "、")))
		b.WriteString(fmt.Sprintf("- 广告关键词(ad_keywords): %s\n\n", strings.Join(rules.AdKeywords, "、")))
	}

	if len(selected) > 0 {
		b.WriteString("【待确认条目列表】\n")
		b.WriteString("item_id | src_path | current_category | review_reason\n")
		for _, it := range selected {
			b.WriteString(fmt.Sprintf("%s | %s | %s | %s\n", it.ID, it.SrcPath, it.Category, it.ReviewReason))
		}
		b.WriteString("\n")
	}

	b.WriteString("【严格 JSON 输出模板】\n")
	b.WriteString("```json\n")
	b.WriteString(`{
  "item_suggestions": [
    {
      "item_id": "条目ID",
      "category": "已启用且非trash的分类名",
      "sub_bucket": "可选子目录或YYYY-MM",
      "suggested_name": "清洗后的文件名或目录名",
      "confidence": 0.9,
      "reason": "简短理由"
    }
  ],
  "rule_changes": [
    {
      "op": "add_category | update_category | delete_category | add_keywords | remove_keywords | add_strip_prefixes | remove_strip_prefixes | add_ad_keywords | remove_ad_keywords",
      "category": "分类名",
      "target_path": "目标目录(add/update_category)",
      "mode": "keyword_sub | archive | date_tree",
      "default_action": "file_move | folder_move | delete | cleanup",
      "priority": 35,
      "sub_folder": "可选子目录名",
      "values": ["关键词或前缀列表"]
    }
  ]
}`)
	b.WriteString("\n```\n")

	prompt := b.String()
	return AIPromptExportResponse{
		Prompt:            prompt,
		ItemCount:         len(selected),
		RuleCategoryCount: enabledCats,
		CharCount:         len([]rune(prompt)),
	}, nil
}

func (s *Service) ImportAIJSON(ctx context.Context, planID string, req AIImportRequest) (AIImportResponse, error) {
	dryRun := req.DryRun == nil || *req.DryRun
	applyRules := req.ApplyRules == nil || *req.ApplyRules
	applyItems := req.ApplyItems == nil || *req.ApplyItems

	if planID != "_rules" {
		if _, err := s.store.GetPlan(ctx, planID); err != nil {
			return AIImportResponse{}, err
		}
	}

	jsonStr := extractJSONBlock(req.RawText)
	if jsonStr == "" {
		return AIImportResponse{}, fmt.Errorf("%w: no JSON object found", ErrInvalidAIJSON)
	}

	var payload struct {
		ItemSuggestions []struct {
			ItemID        string  `json:"item_id"`
			Category      string  `json:"category"`
			SubBucket     string  `json:"sub_bucket"`
			SuggestedName string  `json:"suggested_name"`
			Confidence    float64 `json:"confidence"`
			Reason        string  `json:"reason"`
		} `json:"item_suggestions"`
		RuleChanges []AIRuleChange `json:"rule_changes"`
	}
	if err := json.Unmarshal([]byte(jsonStr), &payload); err != nil {
		return AIImportResponse{}, fmt.Errorf("%w: %v", ErrInvalidAIJSON, err)
	}
	if len(payload.ItemSuggestions) == 0 && len(payload.RuleChanges) == 0 {
		return AIImportResponse{}, fmt.Errorf("%w: both item_suggestions and rule_changes are empty", ErrInvalidAIJSON)
	}

	rules, err := s.store.GetRules(ctx)
	if err != nil {
		rules = DefaultRuleConfig()
	}
	workingRules := cloneRuleConfig(rules)

	resp := AIImportResponse{
		DryRun:    dryRun,
		ItemDiffs: []AIItemDiff{},
		RuleDiffs: []AIRuleDiff{},
	}

	// 1. Validate & simulate rule_changes first so valid new categories can be referenced by item_suggestions.
	if applyRules {
		for idx, rc := range payload.RuleChanges {
			diff := applyRuleChange(&workingRules, rc, idx)
			if diff.Status == "valid" {
				resp.ValidRuleCount++
			} else {
				resp.BlockedRuleCount++
			}
			resp.RuleDiffs = append(resp.RuleDiffs, diff)
		}
	}

	// 2. Validate item_suggestions against workingRules.
	if applyItems && planID != "_rules" {
		allowedCats := make(map[string]CategoryRule)
		for _, c := range workingRules.Categories {
			if c.Enabled && c.DefaultAction != "trash" && c.Mode != "junk" {
				allowedCats[c.Name] = c
			}
		}

		for _, isug := range payload.ItemSuggestions {
			diff := AIItemDiff{
				ItemID:             strings.TrimSpace(isug.ItemID),
				SuggestedCategory:  strings.TrimSpace(isug.Category),
				SuggestedSubBucket: strings.TrimSpace(isug.SubBucket),
				SuggestedName:      strings.TrimSpace(isug.SuggestedName),
				Confidence:         isug.Confidence,
				Reason:             strings.TrimSpace(isug.Reason),
			}
			it, err := s.store.GetPlanItem(ctx, planID, diff.ItemID)
			if err != nil {
				diff.Status = "blocked"
				diff.Error = "条目不存在"
				resp.BlockedItemCount++
				resp.ItemDiffs = append(resp.ItemDiffs, diff)
				continue
			}
			diff.SrcPath = it.SrcPath
			diff.CurrentCategory = it.Category

			if it.ArkLocked {
				diff.Status = "blocked"
				diff.Error = "条目已被 Ark 活跃流水线锁定 (ark_locked)"
				resp.BlockedItemCount++
				resp.ItemDiffs = append(resp.ItemDiffs, diff)
				continue
			}
			if _, ok := allowedCats[diff.SuggestedCategory]; !ok {
				diff.Status = "blocked"
				diff.Error = fmt.Sprintf("不允许或未启用的分类 %q（禁止 trash/junk）", diff.SuggestedCategory)
				resp.BlockedItemCount++
				resp.ItemDiffs = append(resp.ItemDiffs, diff)
				continue
			}
			if hasUnsafePathChars(diff.SuggestedName) || hasUnsafePathChars(diff.SuggestedSubBucket) || diff.SuggestedName == "" {
				diff.Status = "blocked"
				diff.Error = "suggested_name 或 sub_bucket 含非法路径字符（.. / \\）或为空"
				resp.BlockedItemCount++
				resp.ItemDiffs = append(resp.ItemDiffs, diff)
				continue
			}

			diff.Status = "valid"
			resp.ValidItemCount++
			resp.ItemDiffs = append(resp.ItemDiffs, diff)
		}
	}

	// 3. Persist if dry_run=false.
	if !dryRun {
		if applyRules && resp.ValidRuleCount > 0 {
			saved, err := s.store.SaveRules(ctx, workingRules)
			if err != nil {
				return AIImportResponse{}, err
			}
			workingRules = saved
			resp.Applied = true
		}
		if applyItems && planID != "_rules" && resp.ValidItemCount > 0 {
			now := time.Now().Unix()
			for _, d := range resp.ItemDiffs {
				if d.Status != "valid" {
					continue
				}
				conf := d.Confidence
				if conf < 0 {
					conf = 0
				} else if conf > 1 {
					conf = 1
				}
				sug := &AISuggestion{
					Category:      d.SuggestedCategory,
					SubBucket:     d.SuggestedSubBucket,
					SuggestedName: d.SuggestedName,
					Confidence:    conf,
					Reason:        d.Reason,
					Model:         "external_import",
					GeneratedAt:   now,
				}
				_ = s.store.UpdatePlanItemAISuggestion(ctx, planID, d.ItemID, sug)
			}
			resp.Applied = true
		}
		if req.RecomputeAfterRules && applyRules && resp.ValidRuleCount > 0 && planID != "_rules" {
			if _, err := s.RecomputePlan(ctx, planID, false); err == nil {
				resp.Recomputed = true
			}
		}
	}

	resp.Rules = workingRules
	if planID != "_rules" {
		if p, err := s.store.GetPlan(ctx, planID); err == nil {
			resp.Plan = &p
		}
	}
	return resp, nil
}

var reIllegalImportWin = regexp.MustCompile(`[:*?"<>|]`)

func hasUnsafePathChars(s string) bool {
	if s == "" {
		return false
	}
	if strings.Contains(s, "..") || strings.ContainsAny(s, `/\`) || reIllegalImportWin.MatchString(s) {
		return true
	}
	return false
}

func hasUnsafeTargetPath(s string) bool {
	if strings.TrimSpace(s) == "" {
		return true
	}
	if strings.Contains(s, "..") || strings.HasPrefix(s, "/") || strings.HasPrefix(s, `\`) || reIllegalImportWin.MatchString(s) {
		return true
	}
	return false
}

func extractJSONBlock(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```JSON")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	s = strings.TrimSpace(s)
	start := strings.IndexByte(s, '{')
	end := strings.LastIndexByte(s, '}')
	if start >= 0 && end > start {
		return s[start : end+1]
	}
	return ""
}

func cloneRuleConfig(src RuleConfig) RuleConfig {
	b, _ := json.Marshal(src)
	var dst RuleConfig
	_ = json.Unmarshal(b, &dst)
	dst.Normalize()
	return dst
}

func applyRuleChange(cfg *RuleConfig, rc AIRuleChange, idx int) AIRuleDiff {
	diff := AIRuleDiff{
		Index:  idx,
		Op:     rc.Op,
		Target: strings.TrimSpace(rc.Category),
	}
	block := func(msg string) AIRuleDiff {
		diff.Status = "blocked"
		diff.Error = msg
		return diff
	}

	switch rc.Op {
	case "add_category", "update_category":
		catName := strings.TrimSpace(rc.Category)
		if catName == "" || hasUnsafePathChars(catName) {
			return block("分类名不能为空且禁止包含非法路径字符")
		}
		if rc.DefaultAction == "trash" || rc.Mode == "junk" {
			return block("禁止通过 AI 导入新增或修改 trash/junk 直删分类")
		}
		targetPath := strings.TrimSpace(rc.TargetPath)
		if targetPath == "" {
			targetPath = catName
		}
		if hasUnsafeTargetPath(targetPath) {
			return block("target_path 包含非法路径或 .. 穿越")
		}
		mode := rc.Mode
		if mode == "" {
			mode = "keyword_sub"
		}
		act := rc.DefaultAction
		if act == "" {
			act = "file_move"
		}
		prio := rc.Priority
		if prio <= 0 {
			prio = 35
		}

		existingIdx := -1
		for i := range cfg.Categories {
			if cfg.Categories[i].Name == catName {
				existingIdx = i
				break
			}
		}

		if rc.Op == "add_category" && existingIdx >= 0 {
			return block(fmt.Sprintf("分类 %q 已存在", catName))
		}
		if rc.Op == "update_category" && existingIdx < 0 {
			return block(fmt.Sprintf("分类 %q 不存在", catName))
		}

		if rc.Op == "add_category" {
			newCat := CategoryRule{
				ID:            NewID("cat"),
				Name:          catName,
				TargetPath:    targetPath,
				Mode:          mode,
				DefaultAction: act,
				Keywords:      cleanUniqueStrings(rc.Values),
				Priority:      prio,
				Enabled:       true,
			}
			cfg.Categories = append(cfg.Categories, newCat)
			diff.Summary = fmt.Sprintf("新增分类「%s」→ %s/", catName, targetPath)
			diff.After = fmt.Sprintf("%s (%s, %s, 关键词: %s)", catName, mode, act, strings.Join(newCat.Keywords, ", "))
			diff.Status = "valid"
			return diff
		}

		old := cfg.Categories[existingIdx]
		diff.Before = fmt.Sprintf("%s (%s, %s)", old.Name, old.TargetPath, old.DefaultAction)
		if rc.TargetPath != "" {
			cfg.Categories[existingIdx].TargetPath = targetPath
		}
		if rc.Mode != "" {
			cfg.Categories[existingIdx].Mode = mode
		}
		if rc.DefaultAction != "" {
			cfg.Categories[existingIdx].DefaultAction = act
		}
		if rc.Priority > 0 {
			cfg.Categories[existingIdx].Priority = prio
		}
		if len(rc.Values) > 0 {
			cfg.Categories[existingIdx].Keywords = cleanUniqueStrings(rc.Values)
		}
		diff.Summary = fmt.Sprintf("更新分类「%s」", catName)
		diff.After = fmt.Sprintf("%s (%s, %s)", cfg.Categories[existingIdx].Name, cfg.Categories[existingIdx].TargetPath, cfg.Categories[existingIdx].DefaultAction)
		diff.Status = "valid"
		return diff

	case "delete_category":
		catName := strings.TrimSpace(rc.Category)
		targetIdx := -1
		fallbackCount := 0
		for i, c := range cfg.Categories {
			if c.Mode == "fallback" {
				fallbackCount++
			}
			if c.Name == catName {
				targetIdx = i
			}
		}
		if targetIdx < 0 {
			return block(fmt.Sprintf("分类 %q 不存在", catName))
		}
		if cfg.Categories[targetIdx].Mode == "fallback" && fallbackCount <= 1 {
			return block("禁止删除系统中唯一的 fallback 兜底分类")
		}
		diff.Before = catName
		diff.Summary = fmt.Sprintf("删除分类「%s」", catName)
		cfg.Categories = append(cfg.Categories[:targetIdx], cfg.Categories[targetIdx+1:]...)
		diff.Status = "valid"
		return diff

	case "add_keywords", "remove_keywords":
		catName := strings.TrimSpace(rc.Category)
		subFolder := strings.TrimSpace(rc.SubFolder)
		if hasUnsafePathChars(catName) || hasUnsafePathChars(subFolder) {
			return block("category 或 sub_folder 含非法字符")
		}
		vals := cleanUniqueStrings(rc.Values)
		if len(vals) == 0 {
			return block("values 不能为空")
		}
		catIdx := -1
		for i := range cfg.Categories {
			if cfg.Categories[i].Name == catName {
				catIdx = i
				break
			}
		}
		if catIdx < 0 {
			return block(fmt.Sprintf("分类 %q 不存在", catName))
		}
		if subFolder != "" {
			subIdx := -1
			for j := range cfg.Categories[catIdx].SubRules {
				if cfg.Categories[catIdx].SubRules[j].Folder == subFolder {
					subIdx = j
					break
				}
			}
			if rc.Op == "add_keywords" {
				if subIdx < 0 {
					cfg.Categories[catIdx].SubRules = append(cfg.Categories[catIdx].SubRules, AuthorRule{
						Folder: subFolder, Keywords: vals,
					})
				} else {
					diff.Before = strings.Join(cfg.Categories[catIdx].SubRules[subIdx].Keywords, ", ")
					cfg.Categories[catIdx].SubRules[subIdx].Keywords = mergeStrings(cfg.Categories[catIdx].SubRules[subIdx].Keywords, vals)
					diff.After = strings.Join(cfg.Categories[catIdx].SubRules[subIdx].Keywords, ", ")
				}
				diff.Summary = fmt.Sprintf("分类「%s/%s」新增关键词 %d 个", catName, subFolder, len(vals))
			} else {
				if subIdx >= 0 {
					diff.Before = strings.Join(cfg.Categories[catIdx].SubRules[subIdx].Keywords, ", ")
					cfg.Categories[catIdx].SubRules[subIdx].Keywords = removeStrings(cfg.Categories[catIdx].SubRules[subIdx].Keywords, vals)
					diff.After = strings.Join(cfg.Categories[catIdx].SubRules[subIdx].Keywords, ", ")
				}
				diff.Summary = fmt.Sprintf("分类「%s/%s」移除关键词 %d 个", catName, subFolder, len(vals))
			}
		} else {
			diff.Before = strings.Join(cfg.Categories[catIdx].Keywords, ", ")
			if rc.Op == "add_keywords" {
				cfg.Categories[catIdx].Keywords = mergeStrings(cfg.Categories[catIdx].Keywords, vals)
				diff.Summary = fmt.Sprintf("分类「%s」新增关键词 %d 个", catName, len(vals))
			} else {
				cfg.Categories[catIdx].Keywords = removeStrings(cfg.Categories[catIdx].Keywords, vals)
				diff.Summary = fmt.Sprintf("分类「%s」移除关键词 %d 个", catName, len(vals))
			}
			diff.After = strings.Join(cfg.Categories[catIdx].Keywords, ", ")
		}
		diff.Status = "valid"
		return diff

	case "add_strip_prefixes", "remove_strip_prefixes":
		vals := cleanUniqueStrings(rc.Values)
		if len(vals) == 0 {
			return block("values 不能为空")
		}
		diff.Target = "strip_prefixes"
		diff.Before = fmt.Sprintf("%d 项", len(cfg.StripPrefixes))
		if rc.Op == "add_strip_prefixes" {
			cfg.StripPrefixes = mergeStrings(cfg.StripPrefixes, vals)
			diff.Summary = fmt.Sprintf("新增清洗前缀: %s", strings.Join(vals, "、"))
		} else {
			cfg.StripPrefixes = removeStrings(cfg.StripPrefixes, vals)
			diff.Summary = fmt.Sprintf("移除清洗前缀: %s", strings.Join(vals, "、"))
		}
		diff.After = fmt.Sprintf("%d 项", len(cfg.StripPrefixes))
		diff.Status = "valid"
		return diff

	case "add_ad_keywords", "remove_ad_keywords":
		vals := cleanUniqueStrings(rc.Values)
		if len(vals) == 0 {
			return block("values 不能为空")
		}
		diff.Target = "ad_keywords"
		diff.Before = fmt.Sprintf("%d 项", len(cfg.AdKeywords))
		if rc.Op == "add_ad_keywords" {
			cfg.AdKeywords = mergeStrings(cfg.AdKeywords, vals)
			diff.Summary = fmt.Sprintf("新增广告关键词: %s", strings.Join(vals, "、"))
		} else {
			cfg.AdKeywords = removeStrings(cfg.AdKeywords, vals)
			diff.Summary = fmt.Sprintf("移除广告关键词: %s", strings.Join(vals, "、"))
		}
		diff.After = fmt.Sprintf("%d 项", len(cfg.AdKeywords))
		diff.Status = "valid"
		return diff

	default:
		return block(fmt.Sprintf("不支持的规则操作 %q", rc.Op))
	}
}

func cleanUniqueStrings(in []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func mergeStrings(base, add []string) []string {
	seen := make(map[string]bool, len(base))
	out := append([]string(nil), base...)
	for _, s := range base {
		seen[s] = true
	}
	for _, s := range add {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func removeStrings(base, rem []string) []string {
	drop := make(map[string]bool, len(rem))
	for _, s := range rem {
		drop[s] = true
	}
	var out []string
	for _, s := range base {
		if !drop[s] {
			out = append(out, s)
		}
	}
	return out
}

type AICIDPromptRequest struct {
	TargetCID    string `json:"target_cid"`
	TargetKey    string `json:"target_key"`
	Depth        int    `json:"depth"`
	MaxSamples   int    `json:"max_samples"`
	ForceRefresh bool   `json:"force_refresh"`
	UserNote     string `json:"user_note"`
}

type AICIDPromptResponse struct {
	Prompt               string `json:"prompt"`
	TargetCID            string `json:"target_cid"`
	Source               string `json:"source"` // cached_plan_snapshot | ark_scan
	TotalFilesScanned    int    `json:"total_files_scanned"`
	SampledDirs          int    `json:"sampled_dirs"`
	SampledFiles         int    `json:"sampled_files"`
	UnmatchedSampleCount int    `json:"unmatched_sample_count"`
	RuleCategoryCount    int    `json:"rule_category_count"`
	CharCount            int    `json:"char_count"`
}

func (s *Service) PromptFromCID(ctx context.Context, req AICIDPromptRequest) (AICIDPromptResponse, error) {
	targetCID := strings.TrimSpace(req.TargetCID)
	targetKey := strings.TrimSpace(req.TargetKey)
	if targetCID == "" && targetKey == "" {
		return AICIDPromptResponse{}, fmt.Errorf("%w: target_cid or target_key required", ErrValidation)
	}
	depth := req.Depth
	if depth <= 0 {
		depth = 4
	}
	if depth > 10 {
		depth = 10
	}
	maxSamples := req.MaxSamples
	if maxSamples <= 0 {
		maxSamples = 120
	}
	if maxSamples < 10 {
		maxSamples = 10
	}
	if maxSamples > 300 {
		maxSamples = 300
	}

	if targetCID == "" && targetKey != "" {
		if targets, err := s.ListTargets(ctx); err == nil {
			for _, t := range targets {
				if t.TargetKey == targetKey && t.CID != "" {
					targetCID = t.CID
					break
				}
			}
		}
	}

	var snap *SnapshotExport
	source := ""
	if !req.ForceRefresh && targetCID != "" {
		if cached, err := s.store.GetLatestSnapshotByRootCID(ctx, targetCID); err == nil && len(cached.Files) > 0 {
			snap = cached
			source = "cached_plan_snapshot"
		}
	}

	if snap == nil {
		if err := s.checkArkReady(ctx); err != nil {
			return AICIDPromptResponse{}, err
		}
		scanKey := targetKey
		if scanKey == "" {
			tmp, err := s.ark.CreateTempTarget(ctx, "tmp_sample_"+targetCID, targetCID, depth)
			if err != nil {
				return AICIDPromptResponse{}, err
			}
			defer func() {
				_ = s.ark.DeleteTarget(context.Background(), tmp.ID)
			}()
			scanKey = "custom:" + tmp.ID
		}
		if err := s.ark.StartCenterScan(ctx, scanKey, depth, true); err != nil {
			return AICIDPromptResponse{}, err
		}
		cs, err := s.ark.WaitCenterIdle(ctx, time.Second)
		if err != nil {
			return AICIDPromptResponse{}, err
		}
		if cs.Status == "failed" || cs.Status == "cancelled" {
			return AICIDPromptResponse{}, fmt.Errorf("ark scan failed: %s", cs.Error)
		}
		exp, err := s.ark.ExportSnapshot(ctx, scanKey, targetCID)
		if err != nil {
			return AICIDPromptResponse{}, err
		}
		snap = exp
		source = "ark_scan"
	}

	rules, err := s.store.GetRules(ctx)
	if err != nil {
		rules = DefaultRuleConfig()
	}

	// Collect up to 60 representative deduplicated relative directories.
	dirSeen := make(map[string]bool)
	var sampleDirs []string
	sizeByPath := make(map[string]int64, len(snap.Files))
	for _, f := range snap.Files {
		rel := normalizeRel(f.RelPath)
		if rel == "" {
			rel = f.Name
		}
		sizeByPath[rel] = f.Size
		if idx := strings.LastIndexByte(rel, '/'); idx > 0 {
			d := rel[:idx]
			if !dirSeen[d] && len(sampleDirs) < 60 {
				dirSeen[d] = true
				sampleDirs = append(sampleDirs, d)
			}
		}
	}

	// Run in-memory ComputePlan (zero DB persistence).
	trialItems := ComputePlan("sample", targetCID, snap, rules, nil, ActiveLockInfo{})
	var unmatched, matched []PlanItem
	for _, it := range trialItems {
		if it.ReviewRequired || it.Category == CatPending || it.DecisionStatus == "pending_review" {
			unmatched = append(unmatched, it)
		} else {
			matched = append(matched, it)
		}
	}

	// Allocate up to 60% quota to unmatched items, fill remainder evenly from matched items.
	unmatchedQuota := (maxSamples * 60) / 100
	if len(unmatched) < unmatchedQuota {
		unmatchedQuota = len(unmatched)
	}
	var sampled []PlanItem
	sampled = append(sampled, unmatched[:unmatchedQuota]...)
	unmatchedCount := len(sampled)

	rem := maxSamples - len(sampled)
	if rem > 0 && len(matched) > 0 {
		if len(matched) <= rem {
			sampled = append(sampled, matched...)
		} else {
			step := float64(len(matched)) / float64(rem)
			for i := 0; i < rem; i++ {
				idx := int(float64(i) * step)
				if idx >= len(matched) {
					idx = len(matched) - 1
				}
				sampled = append(sampled, matched[idx])
			}
		}
	}
	// If still under maxSamples and unmatched has leftovers, top up.
	if len(sampled) < maxSamples && unmatchedQuota < len(unmatched) {
		need := maxSamples - len(sampled)
		extra := unmatched[unmatchedQuota:]
		if len(extra) > need {
			extra = extra[:need]
		}
		sampled = append(sampled, extra...)
		unmatchedCount += len(extra)
	}

	var b strings.Builder
	b.WriteString("你是网盘目录整理规则助手，请根据以下目录采样与当前规则试跑结果，输出严格 JSON 补充或调整规则（不要输出多余解释）。\n")
	b.WriteString("【安全禁令】\n")
	b.WriteString("1. 严禁新增或修改 default_action=\"trash\" 或 mode=\"junk\" 的规则；\n")
	b.WriteString("2. 严禁在 category / target_path / sub_folder 中包含 `..`、`/`、`\\` 开头或 Windows 非法字符；\n")
	b.WriteString("3. 严禁删除系统中唯一的 fallback 兜底分类。\n\n")

	if note := strings.TrimSpace(req.UserNote); note != "" {
		b.WriteString("【用户补充整理意图】\n")
		b.WriteString(note)
		b.WriteString("\n\n")
	}

	enabledCats := 0
	b.WriteString("【当前规则词库】\n")
	for _, c := range rules.Categories {
		if !c.Enabled {
			continue
		}
		enabledCats++
		b.WriteString(fmt.Sprintf("- 分类: %s (mode=%s, target=%s, action=%s, priority=%d",
			c.Name, c.Mode, c.TargetPath, c.DefaultAction, c.Priority))
		if len(c.Keywords) > 0 {
			b.WriteString(", keywords=" + strings.Join(c.Keywords, "/"))
		}
		b.WriteString(")\n")
	}
	b.WriteString(fmt.Sprintf("- 冗余清洗前缀(strip_prefixes): %s\n", strings.Join(rules.StripPrefixes, "、")))
	b.WriteString(fmt.Sprintf("- 广告关键词(ad_keywords): %s\n\n", strings.Join(rules.AdKeywords, "、")))

	if len(sampleDirs) > 0 {
		b.WriteString(fmt.Sprintf("【代表性子目录（共 %d 个）】\n", len(sampleDirs)))
		for _, d := range sampleDirs {
			b.WriteString("- " + d + "\n")
		}
		b.WriteString("\n")
	}

	b.WriteString(fmt.Sprintf("【采样文件与试跑结果（共 %d 条，其中未清晰命中 %d 条）】\n", len(sampled), unmatchedCount))
	b.WriteString("相对路径 | 体积 | 当前规则试跑结果\n")
	for _, it := range sampled {
		sz := sizeByPath[it.SrcPath]
		if sz == 0 {
			sz = it.SizeBytes
		}
		resLabel := it.Category
		if it.ReviewReason != "" {
			resLabel += " (" + it.ReviewReason + ")"
		}
		b.WriteString(fmt.Sprintf("%s | %dMB | %s\n", it.SrcPath, sz/(1024*1024), resLabel))
	}

	b.WriteString("\n【严格 JSON 输出模板】\n```json\n")
	b.WriteString(`{
  "rule_changes": [
    {
      "op": "add_category | update_category | delete_category | add_keywords | remove_keywords | add_strip_prefixes | remove_strip_prefixes | add_ad_keywords | remove_ad_keywords",
      "category": "分类名",
      "target_path": "目标目录",
      "mode": "keyword_sub | archive | date_tree",
      "default_action": "file_move | folder_move | delete | cleanup",
      "priority": 35,
      "sub_folder": "可选子目录名",
      "values": ["关键词或前缀列表"]
    }
  ]
}`)
	b.WriteString("\n```\n")

	prompt := b.String()
	return AICIDPromptResponse{
		Prompt:               prompt,
		TargetCID:            targetCID,
		Source:               source,
		TotalFilesScanned:    len(snap.Files),
		SampledDirs:          len(sampleDirs),
		SampledFiles:         len(sampled),
		UnmatchedSampleCount: unmatchedCount,
		RuleCategoryCount:    enabledCats,
		CharCount:            len([]rune(prompt)),
	}, nil
}
