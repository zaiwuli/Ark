package archiver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/zaiwuli/Ark/internal/p115"
)

var (
	ErrJobBusy         = errors.New("JOB_BUSY")
	ErrArkOrganizeBusy = errors.New("ARK_ORGANIZE_BUSY")
	ErrArkCircuitOpen  = errors.New("ARK_P115_CIRCUIT_OPEN")
	ErrDryRunRequired  = errors.New("DRY_RUN_REQUIRED")
	ErrItemArkLocked   = errors.New("ITEM_ARK_LOCKED")
	ErrTrashConfirmReq = errors.New("TRASH_CONFIRM_REQUIRED")
	ErrValidation      = errors.New("VALIDATION_ERROR")
)

// P115Operator abstracts the 115 operations used by archiver so unit tests can mock /rb/delete & move/rename.
type P115Operator interface {
	BatchDelete(ctx context.Context, sourceCID string, fids []string) error
	BatchMove(ctx context.Context, sourceCID string, fids []string, targetCID string) error
	BatchRename(ctx context.Context, sourceCID string, renames map[string]string) error
}

type Service struct {
	cfg   Config
	store *Store
	ark   *ArkClient
	gov   *p115.Governor

	// Optional test hook; if nil, Service constructs *p115.Client from ark.db cookie.
	p115Factory func(ctx context.Context) (P115Operator, error)

	// Overridable delays for unit tests.
	trashMinInterval   time.Duration
	trash1500Sleep     time.Duration
	snapshotRefreshLag time.Duration

	mu         sync.Mutex
	activeRun  string
	cancelFunc context.CancelFunc
}

func NewService(cfg Config, st *Store) *Service {
	s := &Service{
		cfg:                cfg,
		store:              st,
		ark:                NewArkClient(cfg.ArkBaseURL, cfg.ArkToken),
		gov:                p115.NewGovernor(600),
		trashMinInterval:   1500 * time.Millisecond,
		trash1500Sleep:     30 * time.Second,
		snapshotRefreshLag: 2 * time.Second,
	}
	s.p115Factory = s.defaultP115Factory
	return s
}

func (s *Service) defaultP115Factory(ctx context.Context) (P115Operator, error) {
	cookie, _, err := s.store.ReadArkP115Cookie(ctx, s.cfg.ArkDBPath(), s.cfg.SecretKeyPath(), s.cfg.SecretKeyHex)
	if err != nil {
		return nil, err
	}
	if cookie == "" {
		return nil, ErrArkCircuitOpen
	}
	return p115.NewClient(cookie, s.gov)
}

func (s *Service) ActiveRunID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activeRun
}

func (s *Service) acquireRun(runID string) (context.Context, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeRun != "" {
		return nil, ErrJobBusy
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.activeRun = runID
	s.cancelFunc = cancel
	return ctx, nil
}

func (s *Service) releaseRun(runID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeRun == runID {
		if s.cancelFunc != nil {
			s.cancelFunc()
		}
		s.activeRun = ""
		s.cancelFunc = nil
	}
}

func (s *Service) CancelRun(runID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeRun == runID && s.cancelFunc != nil {
		s.cancelFunc()
		return true
	}
	return false
}

func (s *Service) GetStatus(ctx context.Context, authenticated bool) StatusResponse {
	resp := StatusResponse{
		App:         "Ark Archiver",
		Version:     AppVersion,
		ListenAddr:  s.cfg.ListenAddr,
		ArkBaseURL:  s.cfg.ArkBaseURL,
		ActiveRunID: s.ActiveRunID(),
		Auth: AuthStatus{
			NoAuthMode:    s.cfg.NoAuth,
			Authenticated: authenticated,
		},
	}

	if st, err := s.ark.GetStatus(ctx); err == nil {
		resp.ArkReachable = true
		resp.ArkSchedulerPaused = st.SchedulerPaused
	}
	if resp.ArkReachable {
		if p, err := s.ark.GetP115Settings(ctx); err == nil {
			resp.ArkP115Enabled = p.Enabled
			resp.ArkCircuitOpen = p.Governor.CircuitOpen
		}
		if cs, err := s.ark.GetCenterState(ctx); err == nil {
			resp.ArkCenterStatus = cs.Status
		}
	}
	return resp
}

func (s *Service) ListTargets(ctx context.Context) ([]TargetOption, error) {
	var out []TargetOption
	p115Cfg, err := s.ark.GetP115Settings(ctx)
	if err != nil {
		return nil, err
	}
	addSys := func(key, name, cid string) {
		if strings.TrimSpace(cid) != "" {
			out = append(out, TargetOption{
				TargetKey: key, Name: name, Kind: "cloud", CID: cid, Depth: 10, Source: "p115_system",
			})
		}
	}
	addSys("sys:cloud:root", "云根目录", p115Cfg.CloudRootCID)
	addSys("sys:cloud:offline", "离线下载", p115Cfg.OfflineRootCID)
	addSys("sys:cloud:output", "解压输出", p115Cfg.CloudOutputCID)
	addSys("sys:cloud:archive_zone", "归档区", p115Cfg.CloudArchiveZoneCID)
	addSys("sys:cloud:archive", "归档区/原包留存", p115Cfg.CloudArchiveCID)
	addSys("sys:cloud:failed", "归档区/异常待查", p115Cfg.CloudFailedCID)
	addSys("sys:cloud:history", "归档区/历史归档", p115Cfg.CloudHistoryCID)

	targets, err := s.ark.ListOrganizeTargets(ctx)
	if err == nil {
		for _, t := range targets {
			if t.Kind != "cloud" {
				continue
			}
			out = append(out, TargetOption{
				ID:        t.ID,
				TargetKey: "custom:" + t.ID,
				Name:      t.Name,
				Kind:      t.Kind,
				CID:       t.Target,
				Depth:     t.Depth,
				Source:    "organizer_target",
				Deletable: true,
			})
		}
	}
	return out, nil
}

func (s *Service) CreateCustomTarget(ctx context.Context, req CreateTargetRequest) (TargetOption, error) {
	name := strings.TrimSpace(req.Name)
	cid := strings.TrimSpace(req.CID)
	if name == "" || cid == "" ||
		strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) ||
		strings.Contains(cid, "..") || strings.ContainsAny(cid, `/\`) {
		return TargetOption{}, fmt.Errorf("%w: valid name and cid are required", ErrValidation)
	}
	depth := req.Depth
	if depth < 1 {
		depth = 10
	}
	if depth > 10 {
		depth = 10
	}
	created, err := s.ark.CreateTempTarget(ctx, name, cid, depth)
	if err != nil {
		return TargetOption{}, err
	}
	return TargetOption{
		ID:        created.ID,
		TargetKey: "custom:" + created.ID,
		Name:      created.Name,
		Kind:      "cloud",
		CID:       created.Target,
		Depth:     created.Depth,
		Source:    "organizer_target",
		Deletable: true,
	}, nil
}

func (s *Service) DeleteCustomTarget(ctx context.Context, rawID string) error {
	id := strings.TrimSpace(rawID)
	if id == "" || strings.HasPrefix(id, "sys:") || strings.HasPrefix(id, "src:") {
		return fmt.Errorf("%w: only custom targets can be deleted", ErrValidation)
	}
	cleanID := strings.TrimPrefix(id, "custom:")
	if cleanID == "" || strings.Contains(cleanID, "..") || strings.ContainsAny(cleanID, `/\`) {
		return fmt.Errorf("%w: invalid target id", ErrValidation)
	}
	err := s.ark.DeleteTarget(ctx, cleanID)
	if err != nil {
		if strings.Contains(err.Error(), "TARGET_NOT_FOUND") || strings.Contains(err.Error(), "HTTP 404") {
			return ErrNotFound
		}
		return err
	}
	return nil
}

func (s *Service) checkArkReady(ctx context.Context) error {
	cs, err := s.ark.GetCenterState(ctx)
	if err != nil {
		return err
	}
	if cs.Status == "running" {
		return ErrArkOrganizeBusy
	}
	p115Cfg, err := s.ark.GetP115Settings(ctx)
	if err != nil {
		return err
	}
	if !p115Cfg.Enabled || p115Cfg.Governor.CircuitOpen {
		return ErrArkCircuitOpen
	}
	return nil
}

func (s *Service) fetchActiveLocks(ctx context.Context) ActiveLockInfo {
	info := ActiveLockInfo{LockedCIDs: make(map[string]bool)}
	pipes, err := s.ark.ListPipelines(ctx)
	if err != nil {
		return info
	}
	for _, p := range pipes {
		st := strings.ToLower(strings.TrimSpace(p.State))
		if st == "done" || st == "completed" || st == "failed" || st == "cancelled" || st == "skipped" {
			continue
		}
		if p.TargetCID != "" {
			info.LockedCIDs[p.TargetCID] = true
		}
		for _, pathStr := range []string{p.SourcePath, p.TargetPath, p.ArchivePath} {
			if strings.TrimSpace(pathStr) != "" {
				info.LockedPaths = append(info.LockedPaths, pathStr)
			}
		}
	}
	return info
}

func (s *Service) fetchJunkSHA1(ctx context.Context) map[string]bool {
	out := make(map[string]bool)
	wb, err := s.ark.GetWorkbench(ctx)
	if err != nil {
		return out
	}
	for _, item := range wb.JunkSHA1Blacklist {
		if sha := strings.ToLower(strings.TrimSpace(item.SHA1)); sha != "" {
			out[sha] = true
		}
	}
	return out
}

func (s *Service) StartScan(ctx context.Context, req ScanRequest) (PlanSummary, RunState, error) {
	req.TargetKey = strings.TrimSpace(req.TargetKey)
	req.TargetCID = strings.TrimSpace(req.TargetCID)
	if req.TargetKey == "" && req.TargetCID == "" {
		return PlanSummary{}, RunState{}, fmt.Errorf("%w: target_key or target_cid required", ErrValidation)
	}
	if err := s.checkArkReady(ctx); err != nil {
		return PlanSummary{}, RunState{}, err
	}

	planID := NewID("pln")
	runID := NewID("run")
	jobCtx, err := s.acquireRun(runID)
	if err != nil {
		return PlanSummary{}, RunState{}, err
	}

	now := time.Now().Unix()
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "归档扫描-" + time.Now().Format("0102-1504")
	}
	recentDays := req.RecentDays
	if recentDays < 0 {
		recentDays = 0
	} else if recentDays > 365 {
		recentDays = 365
	}
	rules, _ := s.store.GetRules(ctx)
	outCID := strings.TrimSpace(req.OutputRootCID)
	if outCID == "" {
		outCID = rules.DefaultOutputRootCID
	}
	if outCID == "" {
		outCID = req.TargetCID
	}
	plan := PlanSummary{
		ID: planID, Name: name, TargetKey: req.TargetKey, RootCID: req.TargetCID,
		OutputRootCID: outCID, RecentDays: recentDays,
		Status: "scanning", CreatedAt: now, UpdatedAt: now,
	}
	run := RunState{
		RunID: runID, PlanID: planID, Mode: "scan", Status: "running",
		StageLabel: "正在触发 Ark 扫描并导出快照…",
		Logs:       []string{"开始扫描任务"}, StartedAt: now,
	}
	_ = s.store.CreatePlan(ctx, plan, nil, nil)
	_ = s.store.SaveRun(ctx, run)

	go s.runScanJob(jobCtx, plan, run, req)
	return plan, run, nil
}

func (s *Service) runScanJob(ctx context.Context, plan PlanSummary, run RunState, req ScanRequest) {
	defer s.releaseRun(run.RunID)

	fail := func(msg string) {
		run.Status = "failed"
		run.StageLabel = msg
		run.Errors = append(run.Errors, msg)
		run.FinishedAt = time.Now().Unix()
		_ = s.store.SaveRun(context.Background(), run)
		_ = s.store.UpdatePlanMeta(context.Background(), plan.ID, "failed", nil, nil, &run.RunID)
	}

	targetKey := req.TargetKey
	var tempTargetID string
	if targetKey == "" && req.TargetCID != "" {
		depth := req.Depth
		if depth <= 0 {
			depth = 10
		}
		tmp, err := s.ark.CreateTempTarget(ctx, "tmp_"+req.TargetCID, req.TargetCID, depth)
		if err != nil {
			fail("创建临时目标失败: " + err.Error())
			return
		}
		tempTargetID = tmp.ID
		targetKey = "custom:" + tmp.ID
		plan.TargetKey = targetKey
		defer func() {
			_ = s.ark.DeleteTarget(context.Background(), tempTargetID)
		}()
	}

	if err := s.ark.StartCenterScan(ctx, targetKey, req.Depth, req.ForceRefresh); err != nil {
		fail("触发 Ark 扫描失败: " + err.Error())
		return
	}

	cs, err := s.ark.WaitCenterIdle(ctx, time.Second)
	if err != nil {
		fail("等待 Ark 扫描中断: " + err.Error())
		return
	}
	if cs.Status == "failed" || cs.Status == "cancelled" {
		fail("Ark 扫描失败: " + cs.Error)
		return
	}

	run.StageLabel = "正在导出快照并执行规则引擎…"
	run.Logs = append(run.Logs, "Ark 扫描完成，开始导出快照")
	_ = s.store.SaveRun(ctx, run)

	snap, err := s.ark.ExportSnapshot(ctx, targetKey, req.TargetCID)
	if err != nil {
		fail("导出 Ark 快照失败: " + err.Error())
		return
	}

	rules, err := s.store.GetRules(ctx)
	if err != nil {
		rules = DefaultRuleConfig()
	}
	junkSHA1 := s.fetchJunkSHA1(ctx)
	locks := s.fetchActiveLocks(ctx)

	if plan.RootCID == "" && len(snap.Files) > 0 {
		// Best effort root CID if scanned by target_key without explicit target_cid
		if targets, err := s.ListTargets(ctx); err == nil {
			for _, t := range targets {
				if t.TargetKey == targetKey && t.CID != "" {
					plan.RootCID = t.CID
					break
				}
			}
		}
	}
	if plan.OutputRootCID == "" {
		if rules.DefaultOutputRootCID != "" {
			plan.OutputRootCID = rules.DefaultOutputRootCID
		} else {
			plan.OutputRootCID = plan.RootCID
		}
	}
	var outSHA1 map[string]string
	if plan.OutputRootCID != "" && plan.OutputRootCID != plan.RootCID {
		outSHA1, _ = s.store.GetOutputSHA1Map(ctx, plan.OutputRootCID)
	}

	items := ComputePlanWithOptions(plan.ID, plan.RootCID, snap, rules, junkSHA1, locks, PlanComputeOptions{
		OutputRootCID: plan.OutputRootCID,
		RecentDays:    plan.RecentDays,
		OutputSHA1Map: outSHA1,
	})
	plan.Status = "ready"
	plan.SnapshotFileCount = len(snap.Files)
	plan.LastRunID = run.RunID
	plan.UpdatedAt = time.Now().Unix()

	// Replace the placeholder plan with full snapshot + items.
	_ = s.store.DeletePlan(context.Background(), plan.ID)
	if err := s.store.CreatePlan(context.Background(), plan, snap, items); err != nil {
		fail("保存方案失败: " + err.Error())
		return
	}

	run.Status = "done"
	run.ProgressCur = len(items)
	run.ProgressTotal = len(items)
	run.StageLabel = fmt.Sprintf("扫描完成，共生成 %d 条整理项", len(items))
	run.Logs = append(run.Logs, run.StageLabel)
	run.FinishedAt = time.Now().Unix()
	_ = s.store.SaveRun(context.Background(), run)
}

func (s *Service) RecomputePlan(ctx context.Context, planID string, resetManual bool) (PlanSummary, error) {
	plan, err := s.store.GetPlan(ctx, planID)
	if err != nil {
		return PlanSummary{}, err
	}
	snap, err := s.store.GetPlanSnapshot(ctx, planID)
	if err != nil {
		return PlanSummary{}, err
	}
	oldItems, err := s.store.ListAllPlanItems(ctx, planID)
	if err != nil {
		return PlanSummary{}, err
	}
	rules, err := s.store.GetRules(ctx)
	if err != nil {
		rules = DefaultRuleConfig()
	}
	junkSHA1 := s.fetchJunkSHA1(ctx)
	locks := s.fetchActiveLocks(ctx)

	var outSHA1 map[string]string
	if plan.OutputRootCID != "" && plan.OutputRootCID != plan.RootCID {
		outSHA1, _ = s.store.GetOutputSHA1Map(ctx, plan.OutputRootCID)
	}
	newItems := ComputePlanWithOptions(planID, plan.RootCID, snap, rules, junkSHA1, locks, PlanComputeOptions{
		OutputRootCID: plan.OutputRootCID,
		RecentDays:    plan.RecentDays,
		OutputSHA1Map: outSHA1,
	})

	if !resetManual {
		byKey := make(map[string]PlanItem, len(oldItems))
		for _, oi := range oldItems {
			if oi.DecisionStatus == "approved" || oi.DecisionStatus == "skipped" {
				byKey[oi.FID+"|"+oi.SrcPath] = oi
			}
		}
		for i := range newItems {
			if old, ok := byKey[newItems[i].FID+"|"+newItems[i].SrcPath]; ok && !newItems[i].ArkLocked {
				newItems[i].ActionType = old.ActionType
				newItems[i].ExecPhase = old.ExecPhase
				newItems[i].Category = old.Category
				newItems[i].SubBucket = old.SubBucket
				newItems[i].DstPath = old.DstPath
				newItems[i].DecisionStatus = old.DecisionStatus
				newItems[i].Rollbackable = old.Rollbackable
			}
		}
	}

	if err := s.store.ReplacePlanItems(ctx, planID, "ready", newItems); err != nil {
		return PlanSummary{}, err
	}
	return s.store.GetPlan(ctx, planID)
}

func (s *Service) DecideItem(ctx context.Context, planID, itemID string, req ItemDecisionRequest) (PlanItem, PlanSummary, error) {
	if strings.Contains(req.CustomDstPath, "..") || strings.Contains(req.CustomName, "..") {
		return PlanItem{}, PlanSummary{}, fmt.Errorf("%w: path traversal not allowed", ErrValidation)
	}
	it, err := s.store.GetPlanItem(ctx, planID, itemID)
	if err != nil {
		return PlanItem{}, PlanSummary{}, err
	}
	if it.ArkLocked {
		return PlanItem{}, PlanSummary{}, ErrItemArkLocked
	}
	rules, _ := s.store.GetRules(ctx)

	if err := applyDecision(&it, req, rules); err != nil {
		return PlanItem{}, PlanSummary{}, err
	}
	if err := s.store.UpdatePlanItem(ctx, it); err != nil {
		return PlanItem{}, PlanSummary{}, err
	}
	f := false
	_ = s.store.UpdatePlanMeta(ctx, planID, "", &f, nil, nil)
	plan, err := s.store.GetPlan(ctx, planID)
	return it, plan, err
}

func (s *Service) BatchDecide(ctx context.Context, planID string, req BatchDecisionRequest) (int, PlanSummary, error) {
	if _, err := s.store.GetPlan(ctx, planID); err != nil {
		return 0, PlanSummary{}, err
	}
	rules, _ := s.store.GetRules(ctx)
	updated := 0
	for _, id := range req.ItemIDs {
		it, err := s.store.GetPlanItem(ctx, planID, id)
		if err != nil || it.ArkLocked {
			continue
		}
		single := ItemDecisionRequest{
			Decision:    req.Decision,
			Category:    req.Category,
			YearMonth:   req.YearMonth,
			AuthorOrSub: req.AuthorOrSub,
		}
		if err := applyDecision(&it, single, rules); err != nil {
			continue
		}
		if err := s.store.UpdatePlanItem(ctx, it); err == nil {
			updated++
		}
	}
	if updated > 0 {
		f := false
		_ = s.store.UpdatePlanMeta(ctx, planID, "", &f, nil, nil)
	}
	plan, err := s.store.GetPlan(ctx, planID)
	return updated, plan, err
}

func applyDecision(it *PlanItem, req ItemDecisionRequest, rules RuleConfig) error {
	switch req.Decision {
	case "skip":
		it.DecisionStatus = "skipped"
		return nil
	case "reset":
		it.DstPath = it.SuggestedDstPath
		if it.ReviewRequired {
			it.DecisionStatus = "pending_review"
		} else {
			it.DecisionStatus = "auto_ready"
		}
		return nil
	case "trash":
		it.ActionType = "trash"
		it.ExecPhase = 0
		it.Category = CatCleanup
		it.SubBucket = "人工确认直删"
		it.DstPath = ""
		it.Rollbackable = false
		it.DecisionStatus = "approved"
		return nil
	case "move_delete":
		it.ActionType = "delete"
		it.ExecPhase = 1
		it.Category = CatDelete
		it.SubBucket = "人工确认待删"
		it.Rollbackable = true
		base := path.Base(it.SrcPath)
		if req.CustomName != "" {
			base = CleanNameWithOptions(req.CustomName, it.IsDir, req.YearMonth, rules.StripPrefixes, rules.CleanOptions)
		}
		it.DstPath = path.Join(CatDelete, "人工确认待删", base)
		it.DecisionStatus = "approved"
		return nil
	case "move_cleanup":
		it.ActionType = "cleanup"
		it.ExecPhase = 1
		it.Category = CatCleanup
		it.SubBucket = "人工确认待清理"
		it.Rollbackable = true
		base := path.Base(it.SrcPath)
		if req.CustomName != "" {
			base = CleanNameWithOptions(req.CustomName, it.IsDir, req.YearMonth, rules.StripPrefixes, rules.CleanOptions)
		}
		it.DstPath = path.Join(CatCleanup, base)
		it.DecisionStatus = "approved"
		return nil
	case "approve":
		if it.IsDir {
			it.ActionType = "folder_move"
			it.ExecPhase = 2
		} else {
			it.ActionType = "file_move"
			it.ExecPhase = 3
		}
		it.Rollbackable = true
		if req.Category != "" {
			it.Category = req.Category
		}
		if req.CustomDstPath != "" {
			it.DstPath = normalizeRel(req.CustomDstPath)
			it.DecisionStatus = "approved"
			return nil
		}
		rawName := path.Base(it.SrcPath)
		if req.CustomName != "" {
			rawName = req.CustomName
		}
		cleaned := CleanNameWithOptions(rawName, it.IsDir, req.YearMonth, rules.StripPrefixes, rules.CleanOptions)
		switch it.Category {
		case CatHotel:
			if len(req.YearMonth) == 7 {
				it.DstPath = path.Join(CatHotel, req.YearMonth[:4]+"年", req.YearMonth, cleaned)
			} else if len(req.YearMonth) == 4 {
				it.DstPath = path.Join(CatHotel, req.YearMonth+"年", "未标注月份", cleaned)
			} else if it.DstPath == "" {
				it.DstPath = path.Join(CatHotel, "未标注日期", "未标注年份_有文字描述", cleaned)
			} else {
				it.DstPath = path.Join(path.Dir(it.DstPath), cleaned)
			}
		case CatAuthor:
			sub := req.AuthorOrSub
			if sub == "" {
				sub = it.SubBucket
			}
			if sub == "" {
				sub = "其他自拍与人设"
			}
			it.SubBucket = sub
			it.DstPath = path.Join(CatAuthor, sub, cleaned)
		case CatArchive:
			sub := req.AuthorOrSub
			if sub == "" {
				sub = "其他"
			}
			it.DstPath = path.Join(CatArchive, sub, cleaned)
		case CatDelete:
			it.ActionType = "delete"
			it.ExecPhase = 1
			it.DstPath = path.Join(CatDelete, cleaned)
		case CatCleanup:
			it.ActionType = "cleanup"
			it.ExecPhase = 1
			it.DstPath = path.Join(CatCleanup, cleaned)
		default:
			targetBase := it.Category
			for _, c := range rules.Categories {
				if c.Name == it.Category {
					if c.TargetPath != "" {
						targetBase = c.TargetPath
					}
					if c.Mode == "date_tree" && len(req.YearMonth) == 7 {
						it.DstPath = path.Join(targetBase, req.YearMonth[:4]+"年", req.YearMonth, cleaned)
					} else if c.Mode == "date_tree" && len(req.YearMonth) == 4 {
						it.DstPath = path.Join(targetBase, req.YearMonth+"年", "未标注月份", cleaned)
					} else if req.AuthorOrSub != "" {
						it.SubBucket = req.AuthorOrSub
						it.DstPath = path.Join(targetBase, req.AuthorOrSub, cleaned)
					} else {
						it.DstPath = path.Join(targetBase, cleaned)
					}
					it.DecisionStatus = "approved"
					return nil
				}
			}
			it.DstPath = path.Join(targetBase, cleaned)
		}
		it.DecisionStatus = "approved"
		return nil
	default:
		return fmt.Errorf("%w: invalid decision %q", ErrValidation, req.Decision)
	}
}

func (s *Service) StartExecute(ctx context.Context, planID string, req ExecuteRequest) (RunState, error) {
	plan, err := s.store.GetPlan(ctx, planID)
	if err != nil {
		return RunState{}, err
	}
	if !req.DryRun && !plan.DryRunPassed {
		return RunState{}, ErrDryRunRequired
	}
	if err := s.checkArkReady(ctx); err != nil {
		return RunState{}, err
	}

	allItems, err := s.store.ListAllPlanItems(ctx, planID)
	if err != nil {
		return RunState{}, err
	}

	selected := selectItemsForExec(allItems, req)
	if len(selected) == 0 {
		return RunState{}, fmt.Errorf("%w: no executable items", ErrValidation)
	}

	hasTrash := false
	for _, it := range selected {
		if it.ActionType == "trash" {
			hasTrash = true
			break
		}
	}
	if !req.DryRun && hasTrash && !req.ConfirmTrash {
		return RunState{}, ErrTrashConfirmReq
	}

	runID := NewID("run")
	jobCtx, err := s.acquireRun(runID)
	if err != nil {
		return RunState{}, err
	}

	mode := "exec"
	stage := "准备执行四段式归档…"
	if req.DryRun {
		mode = "dry_run"
		stage = "准备预演校验…"
	}
	run := RunState{
		RunID: runID, PlanID: planID, Mode: mode, Status: "running",
		ProgressTotal: len(selected), StageLabel: stage,
		Logs: []string{stage}, StartedAt: time.Now().Unix(),
	}
	_ = s.store.SaveRun(ctx, run)
	if !req.DryRun {
		_ = s.store.UpdatePlanMeta(ctx, planID, "executing", nil, nil, &runID)
	}

	go s.runExecJob(jobCtx, plan, run, selected, req)
	return run, nil
}

func selectItemsForExec(items []PlanItem, req ExecuteRequest) []PlanItem {
	idSet := make(map[string]bool, len(req.ItemIDs))
	for _, id := range req.ItemIDs {
		idSet[id] = true
	}
	var out []PlanItem
	for _, it := range items {
		if it.ArkLocked || it.DecisionStatus == "skipped" || it.DecisionStatus == "executed" {
			continue
		}
		switch req.Scope {
		case "approved_only":
			if it.DecisionStatus != "approved" {
				continue
			}
		case "selected":
			if !idSet[it.ID] {
				continue
			}
		default: // all_ready
			if it.DecisionStatus != "auto_ready" && it.DecisionStatus != "approved" {
				continue
			}
		}
		out = append(out, it)
	}
	return out
}

func (s *Service) runExecJob(ctx context.Context, plan PlanSummary, run RunState, items []PlanItem, req ExecuteRequest) {
	defer s.releaseRun(run.RunID)

	var p0, p1, p2, p3, p4 []PlanItem
	for _, it := range items {
		switch it.ExecPhase {
		case 0:
			p0 = append(p0, it)
		case 1:
			p1 = append(p1, it)
		case 2:
			p2 = append(p2, it)
		case 4:
			p4 = append(p4, it)
		default:
			p3 = append(p3, it)
		}
	}
	// Phase 2: deepest source path first to avoid parent-before-child moves.
	sort.SliceStable(p2, func(i, j int) bool {
		di := strings.Count(p2[i].SrcPath, "/")
		dj := strings.Count(p2[j].SrcPath, "/")
		if di != dj {
			return di > dj
		}
		return p2[i].SrcPath < p2[j].SrcPath
	})

	batchSize := req.BatchSize
	if batchSize <= 0 || batchSize > 1500 {
		batchSize = 1500
	}
	interval := time.Duration(req.BatchIntervalSec) * time.Second
	if req.BatchIntervalSec <= 0 {
		interval = 30 * time.Second
	}

	if req.DryRun {
		s.runDryRun(ctx, plan, run, p0, p1, p2, p3)
		return
	}

	syncSHA1 := req.SyncJunkSHA1 == nil || *req.SyncJunkSHA1
	refreshSnap := req.RefreshArkSnapshot == nil || *req.RefreshArkSnapshot

	// Phase 0: trash via p115.BatchDelete
	if len(p0) > 0 {
		run.Phase = 0
		run.StageLabel = fmt.Sprintf("Phase 0: 直删 115 回收站（%d 条）", len(p0))
		run.Logs = append(run.Logs, run.StageLabel)
		_ = s.store.SaveRun(ctx, run)

		p115Op, err := s.p115Factory(ctx)
		if err != nil {
			run.Status = "failed"
			run.Errors = append(run.Errors, "初始化 115 客户端失败: "+err.Error())
			run.FinishedAt = time.Now().Unix()
			_ = s.store.SaveRun(context.Background(), run)
			_ = s.store.UpdatePlanMeta(context.Background(), plan.ID, "ready", nil, nil, &run.RunID)
			return
		}

		// Group by src_cid so BatchDelete invalidates exact parent cache.
		byCID := make(map[string][]PlanItem)
		var cids []string
		for _, it := range p0 {
			if _, ok := byCID[it.SrcCID]; !ok {
				cids = append(cids, it.SrcCID)
			}
			byCID[it.SrcCID] = append(byCID[it.SrcCID], it)
		}
		sort.Strings(cids)

		processed := 0
		for _, cid := range cids {
			group := byCID[cid]
			for i := 0; i < len(group); i += 50 {
				if ctx.Err() != nil {
					run.Status = "cancelled"
					run.FinishedAt = time.Now().Unix()
					_ = s.store.SaveRun(context.Background(), run)
					return
				}
				end := i + 50
				if end > len(group) {
					end = len(group)
				}
				chunk := group[i:end]
				fids := make([]string, 0, len(chunk))
				for _, it := range chunk {
					if it.FID != "" {
						fids = append(fids, it.FID)
					}
				}
				if len(fids) > 0 {
					if err := p115Op.BatchDelete(ctx, cid, fids); err != nil {
						run.Summary.Failed += len(chunk)
						run.Errors = append(run.Errors, fmt.Sprintf("BatchDelete(%s): %v", cid, err))
						for _, it := range chunk {
							_ = s.store.UpdatePlanItemExecution(context.Background(), plan.ID, it.ID, "failed")
						}
						continue
					}
				}
				now := time.Now().Unix()
				for _, it := range chunk {
					synced := false
					if syncSHA1 && it.SizeBytes > 0 && it.SHA1 != "" && it.Category == CatCleanup {
						if err := s.ark.BlacklistSHA1(ctx, it.SHA1, path.Base(it.SrcPath)); err == nil {
							synced = true
							run.Summary.SHA1Synced++
						}
					}
					_ = s.store.AddTrashAudit(context.Background(), TrashAuditEntry{
						ID: NewID("ta"), RunID: run.RunID, FID: it.FID, SrcCID: it.SrcCID,
						Name: path.Base(it.SrcPath), SrcPath: it.SrcPath, SHA1: it.SHA1,
						SizeBytes: it.SizeBytes, Reason: it.RuleReason, SHA1Synced: synced, DeletedAt: now,
					})
					_ = s.store.UpdatePlanItemExecution(context.Background(), plan.ID, it.ID, "executed")
					run.Summary.Trashed++
				}
				processed += len(chunk)
				run.ProgressCur += len(chunk)
				_ = s.store.SaveRun(ctx, run)

				if processed%1500 == 0 && s.trash1500Sleep > 0 {
					select {
					case <-ctx.Done():
					case <-time.After(s.trash1500Sleep):
					}
				} else if s.trashMinInterval > 0 {
					select {
					case <-ctx.Done():
					case <-time.After(s.trashMinInterval):
					}
				}
			}
		}
	}

	// Phase 1..3 via Ark exec-csv
	phases := []struct {
		num   int
		label string
		items []PlanItem
	}{
		{1, "Phase 1: 隔离移入待删除/待清理", p1},
		{2, "Phase 2: 合集整夹移动", p2},
		{3, "Phase 3: 单文件拆壳提级与归档", p3},
	}

	// Compute total batches across phases 1..3.
	totalBatches := 0
	for _, ph := range phases {
		if len(ph.items) > 0 {
			totalBatches += (len(ph.items) + batchSize - 1) / batchSize
		}
	}
	run.BatchTotal = totalBatches
	batchIdx := 0

	execRootCID := plan.OutputRootCID
	if execRootCID == "" {
		execRootCID = plan.RootCID
	}
	var movedForIndex []OutputSHA1Entry

	for _, ph := range phases {
		if len(ph.items) == 0 {
			continue
		}
		run.Phase = ph.num
		for i := 0; i < len(ph.items); i += batchSize {
			if ctx.Err() != nil {
				run.Status = "cancelled"
				run.FinishedAt = time.Now().Unix()
				_ = s.store.SaveRun(context.Background(), run)
				return
			}
			end := i + batchSize
			if end > len(ph.items) {
				end = len(ph.items)
			}
			chunk := ph.items[i:end]
			batchIdx++
			run.BatchCur = batchIdx
			run.StageLabel = fmt.Sprintf("%s（批次 %d/%d，%d 条）", ph.label, batchIdx, totalBatches, len(chunk))
			run.Logs = append(run.Logs, run.StageLabel)
			_ = s.store.SaveRun(ctx, run)

			csvItems := make([]ArkExecCSVItem, 0, len(chunk))
			for _, it := range chunk {
				csvItems = append(csvItems, ArkExecCSVItem{
					ActionType: it.ActionType,
					SrcPath:    it.SrcPath,
					DstPath:    it.DstPath,
					FID:        it.FID,
					SrcCID:     it.SrcCID,
				})
			}
			if _, err := s.ark.ExecCSV(ctx, ArkExecCSVRequest{
				RootCID: execRootCID, DryRun: false, Items: csvItems,
			}); err != nil {
				run.Summary.Failed += len(chunk)
				run.Errors = append(run.Errors, fmt.Sprintf("exec-csv batch %d: %v", batchIdx, err))
				for _, it := range chunk {
					_ = s.store.UpdatePlanItemExecution(context.Background(), plan.ID, it.ID, "failed")
				}
				continue
			}
			cs, err := s.ark.WaitCenterIdle(ctx, time.Second)
			if err != nil || cs.Status == "failed" {
				msg := cs.Error
				if err != nil {
					msg = err.Error()
				}
				run.Summary.Failed += len(chunk)
				run.Errors = append(run.Errors, fmt.Sprintf("exec-csv batch %d failed: %s", batchIdx, msg))
				for _, it := range chunk {
					_ = s.store.UpdatePlanItemExecution(context.Background(), plan.ID, it.ID, "failed")
				}
				continue
			}

			// Immediately archive undo-log to run_undo_batches so multi-batch rollback survives TTL/overwrites.
			if ulog, err := s.ark.GetCSVUndoLog(ctx); err == nil {
				ub, _ := json.Marshal(ulog)
				_ = s.store.SaveUndoBatch(context.Background(), UndoBatchRecord{
					ID: NewID("ub"), RunID: run.RunID, BatchIndex: batchIdx,
					RootCID: execRootCID, UndoJSON: string(ub), CreatedAt: time.Now().Unix(),
				})
				run.Summary.RollbackableEntries += len(ulog.Entries)
			}

			for _, it := range chunk {
				_ = s.store.UpdatePlanItemExecution(context.Background(), plan.ID, it.ID, "executed")
				run.Summary.Moved++
				if it.ActionType == "file_move" && it.SHA1 != "" {
					movedForIndex = append(movedForIndex, OutputSHA1Entry{
						SHA1:      it.SHA1,
						DstPath:   it.DstPath,
						Name:      path.Base(it.DstPath),
						SizeBytes: it.SizeBytes,
					})
				}
			}
			run.ProgressCur += len(chunk)
			_ = s.store.SaveRun(ctx, run)

			if batchIdx < totalBatches && interval > 0 {
				select {
				case <-ctx.Done():
				case <-time.After(interval):
				}
			}
		}
	}

	// Incremental SHA1 index accumulation for cross-root moves.
	if execRootCID != "" && execRootCID != plan.RootCID && len(movedForIndex) > 0 {
		_, _ = s.store.UpsertOutputSHA1Index(context.Background(), execRootCID, movedForIndex)
	}

	// Phase 4: clean empty old date shells after verifying all child items under each shell succeeded.
	if len(p4) > 0 && ctx.Err() == nil {
		run.Phase = 4
		run.StageLabel = fmt.Sprintf("Phase 4: 安全清理搬空旧日期壳（%d 个）", len(p4))
		run.Logs = append(run.Logs, run.StageLabel)
		_ = s.store.SaveRun(ctx, run)

		latestItems, _ := s.store.ListAllPlanItems(context.Background(), plan.ID)
		p115Op, p115Err := s.p115Factory(ctx)
		for _, shellIt := range p4 {
			prefix := shellIt.SrcPath + "/"
			shellSafe := true
			hasChildren := false
			for _, child := range latestItems {
				if child.ID == shellIt.ID {
					continue
				}
				if strings.HasPrefix(child.SrcPath, prefix) {
					hasChildren = true
					if child.ArkLocked || child.ReviewRequired || child.DecisionStatus != "executed" {
						shellSafe = false
						break
					}
				}
			}
			if !hasChildren || !shellSafe {
				run.Summary.Skipped++
				_ = s.store.UpdatePlanItemExecution(context.Background(), plan.ID, shellIt.ID, "skipped")
				run.Logs = append(run.Logs, fmt.Sprintf("Phase 4 安全跳过非空或存在未完成/锁定项的日期壳: %s", shellIt.SrcPath))
				continue
			}
			if p115Err != nil || shellIt.FID == "" {
				run.Summary.Failed++
				_ = s.store.UpdatePlanItemExecution(context.Background(), plan.ID, shellIt.ID, "failed")
				continue
			}
			if err := p115Op.BatchDelete(ctx, shellIt.SrcCID, []string{shellIt.FID}); err != nil {
				run.Summary.Failed++
				run.Errors = append(run.Errors, fmt.Sprintf("Phase 4 BatchDelete(%s): %v", shellIt.SrcPath, err))
				_ = s.store.UpdatePlanItemExecution(context.Background(), plan.ID, shellIt.ID, "failed")
				continue
			}
			_ = s.store.AddTrashAudit(context.Background(), TrashAuditEntry{
				ID: NewID("ta"), RunID: run.RunID, FID: shellIt.FID, SrcCID: shellIt.SrcCID,
				Name: path.Base(shellIt.SrcPath), SrcPath: shellIt.SrcPath,
				Reason: shellIt.RuleReason, DeletedAt: time.Now().Unix(),
			})
			_ = s.store.UpdatePlanItemExecution(context.Background(), plan.ID, shellIt.ID, "executed")
			run.Summary.Trashed++
			run.ProgressCur++
		}
		_ = s.store.SaveRun(ctx, run)
	}

	if refreshSnap && s.ark != nil {
		if s.snapshotRefreshLag > 0 {
			select {
			case <-ctx.Done():
			case <-time.After(s.snapshotRefreshLag):
			}
		}
		if err := s.ark.StartCenterScan(context.Background(), plan.TargetKey, 0, true); err == nil {
			run.Summary.ArkSnapshotRefresh = true
		}
	}

	run.Status = "done"
	if run.Summary.Failed > 0 && run.Summary.Moved == 0 && run.Summary.Trashed == 0 {
		run.Status = "failed"
	}
	run.StageLabel = "执行完成"
	run.FinishedAt = time.Now().Unix()
	_ = s.store.SaveRun(context.Background(), run)
	_ = s.store.UpdatePlanMeta(context.Background(), plan.ID, "completed", nil, nil, &run.RunID)
}

func (s *Service) runDryRun(ctx context.Context, plan PlanSummary, run RunState, p0, p1, p2, p3 []PlanItem) {
	defer s.releaseRun(run.RunID)

	for _, it := range p0 {
		if strings.TrimSpace(it.FID) == "" {
			run.Errors = append(run.Errors, fmt.Sprintf("trash 条目 %s 缺少 FID", it.SrcPath))
		}
	}

	var csvItems []ArkExecCSVItem
	for _, list := range [][]PlanItem{p1, p2, p3} {
		for _, it := range list {
			csvItems = append(csvItems, ArkExecCSVItem{
				ActionType: it.ActionType, SrcPath: it.SrcPath, DstPath: it.DstPath,
				FID: it.FID, SrcCID: it.SrcCID,
			})
		}
	}

	execRootCID := plan.OutputRootCID
	if execRootCID == "" {
		execRootCID = plan.RootCID
	}
	if len(csvItems) > 0 {
		if _, err := s.ark.ExecCSV(ctx, ArkExecCSVRequest{
			RootCID: execRootCID, DryRun: true, Items: csvItems,
		}); err != nil {
			run.Errors = append(run.Errors, "Ark exec-csv 预演失败: "+err.Error())
		} else {
			cs, err := s.ark.WaitCenterIdle(ctx, 500*time.Millisecond)
			if err != nil || cs.Status == "failed" {
				run.Errors = append(run.Errors, "Ark exec-csv 预演失败: "+cs.Error)
			}
		}
	}

	now := time.Now().Unix()
	if len(run.Errors) == 0 {
		passed := true
		_ = s.store.UpdatePlanMeta(context.Background(), plan.ID, "ready", &passed, &now, &run.RunID)
		run.Status = "done"
		run.ProgressCur = run.ProgressTotal
		run.StageLabel = fmt.Sprintf("预演通过（回收站 %d 条，移动/改名 %d 条）", len(p0), len(csvItems))
		run.Logs = append(run.Logs, run.StageLabel)
	} else {
		passed := false
		_ = s.store.UpdatePlanMeta(context.Background(), plan.ID, "ready", &passed, &now, &run.RunID)
		run.Status = "failed"
		run.StageLabel = "预演发现错误，已阻断真实执行"
	}
	run.FinishedAt = now
	_ = s.store.SaveRun(context.Background(), run)
}

func (s *Service) StartRollback(ctx context.Context, targetRunID string) (RunState, error) {
	origRun, err := s.store.GetRun(ctx, targetRunID)
	if err != nil {
		return RunState{}, err
	}
	batches, err := s.store.ListUndoBatchesDesc(ctx, targetRunID)
	if err != nil {
		return RunState{}, err
	}
	if len(batches) == 0 {
		return RunState{}, ErrNotFound
	}
	if err := s.checkArkReady(ctx); err != nil {
		return RunState{}, err
	}

	rbRunID := NewID("run_rb")
	jobCtx, err := s.acquireRun(rbRunID)
	if err != nil {
		return RunState{}, err
	}

	totalEntries := 0
	var parsedLogs []ArkCSVUndoLog
	for _, b := range batches {
		var ulog ArkCSVUndoLog
		if json.Unmarshal([]byte(b.UndoJSON), &ulog) == nil {
			parsedLogs = append(parsedLogs, ulog)
			totalEntries += len(ulog.Entries)
		}
	}

	run := RunState{
		RunID: rbRunID, PlanID: origRun.PlanID, Mode: "rollback", Status: "running",
		BatchTotal: len(parsedLogs), ProgressTotal: totalEntries,
		StageLabel: fmt.Sprintf("正在回滚 %d 个批次（共 %d 条移动/改名，不含回收站）…", len(parsedLogs), totalEntries),
		Logs:       []string{"开始安全回滚（严格排除回收站记录）"}, StartedAt: time.Now().Unix(),
	}
	_ = s.store.SaveRun(ctx, run)

	go s.runRollbackJob(jobCtx, run, parsedLogs)
	return run, nil
}

func (s *Service) runRollbackJob(ctx context.Context, run RunState, batches []ArkCSVUndoLog) {
	defer s.releaseRun(run.RunID)

	// Single batch: delegate directly to Ark's /exec-csv/rollback if available.
	if len(batches) == 1 {
		if _, err := s.ark.RollbackCSV(ctx); err == nil {
			cs, werr := s.ark.WaitCenterIdle(ctx, time.Second)
			if werr == nil && cs.Status == "done" {
				run.Status = "done"
				run.BatchCur = 1
				run.ProgressCur = run.ProgressTotal
				run.Summary.Moved = run.ProgressTotal
				run.StageLabel = "已通过 Ark 回滚全部可回滚记录"
				run.FinishedAt = time.Now().Unix()
				_ = s.store.SaveRun(context.Background(), run)
				return
			}
		}
	}

	// Multi-batch or post-TTL fallback: replay reverse rename/move via read-only 115 client.
	p115Op, err := s.p115Factory(ctx)
	if err != nil {
		run.Status = "failed"
		run.Errors = append(run.Errors, "初始化 115 客户端失败: "+err.Error())
		run.FinishedAt = time.Now().Unix()
		_ = s.store.SaveRun(context.Background(), run)
		return
	}

	for bi, ulog := range batches {
		run.BatchCur = bi + 1
		for ei := len(ulog.Entries) - 1; ei >= 0; ei-- {
			if ctx.Err() != nil {
				run.Status = "cancelled"
				run.FinishedAt = time.Now().Unix()
				_ = s.store.SaveRun(context.Background(), run)
				return
			}
			ent := ulog.Entries[ei]
			if ent.Renamed && ent.OldName != "" && ent.OldName != ent.NewName {
				if err := p115Op.BatchRename(ctx, ent.NewParent, map[string]string{ent.FID: ent.OldName}); err != nil {
					run.Summary.Failed++
					run.Errors = append(run.Errors, fmt.Sprintf("rename back %s: %v", ent.FID, err))
					continue
				}
				run.Summary.Renamed++
			}
			if ent.Moved && ent.OldParent != "" && ent.OldParent != ent.NewParent {
				if err := p115Op.BatchMove(ctx, ent.NewParent, []string{ent.FID}, ent.OldParent); err != nil {
					run.Summary.Failed++
					run.Errors = append(run.Errors, fmt.Sprintf("move back %s: %v", ent.FID, err))
					continue
				}
				run.Summary.Moved++
			}
			run.ProgressCur++
		}
		_ = s.store.SaveRun(ctx, run)
	}

	run.Status = "done"
	run.StageLabel = fmt.Sprintf("多批回滚完成（成功 %d，失败 %d）", run.ProgressCur, run.Summary.Failed)
	run.FinishedAt = time.Now().Unix()
	_ = s.store.SaveRun(context.Background(), run)
}

func (s *Service) PreviewName(ctx context.Context, planID, rawName, yearMonth string) (string, error) {
	rules, err := s.store.GetRules(ctx)
	if err != nil {
		rules = DefaultRuleConfig()
	}
	isDir := filepath.Ext(strings.TrimSpace(rawName)) == ""
	return CleanNameWithOptions(rawName, isDir, yearMonth, rules.StripPrefixes, rules.CleanOptions), nil
}

func (s *Service) SyncOutputIndex(ctx context.Context, req OutputIndexSyncRequest) (OutputIndexSyncResponse, error) {
	outCID := strings.TrimSpace(req.OutputRootCID)
	if outCID == "" {
		if rules, err := s.store.GetRules(ctx); err == nil {
			outCID = rules.DefaultOutputRootCID
		}
	}
	if outCID == "" {
		return OutputIndexSyncResponse{}, fmt.Errorf("%w: output_root_cid is required", ErrValidation)
	}
	depth := req.Depth
	if depth <= 0 || depth > 10 {
		depth = 10
	}
	forceRefresh := req.ForceRefresh == nil || *req.ForceRefresh

	if err := s.checkArkReady(ctx); err != nil {
		return OutputIndexSyncResponse{}, err
	}

	tmp, err := s.ark.CreateTempTarget(ctx, "tmp_idx_"+outCID, outCID, depth)
	if err != nil {
		return OutputIndexSyncResponse{}, err
	}
	defer func() {
		_ = s.ark.DeleteTarget(context.Background(), tmp.ID)
	}()

	scanKey := "custom:" + tmp.ID
	if err := s.ark.StartCenterScan(ctx, scanKey, depth, forceRefresh); err != nil {
		return OutputIndexSyncResponse{}, err
	}
	cs, err := s.ark.WaitCenterIdle(ctx, time.Second)
	if err != nil {
		return OutputIndexSyncResponse{}, err
	}
	if cs.Status == "failed" || cs.Status == "cancelled" {
		return OutputIndexSyncResponse{}, fmt.Errorf("ark scan failed: %s", cs.Error)
	}
	snap, err := s.ark.ExportSnapshot(ctx, scanKey, outCID)
	if err != nil {
		return OutputIndexSyncResponse{}, err
	}

	entries := make([]OutputSHA1Entry, 0, len(snap.Files))
	for _, f := range snap.Files {
		if strings.TrimSpace(f.SHA1) == "" {
			continue
		}
		rel := normalizeRel(f.RelPath)
		if rel == "" {
			rel = f.Name
		}
		entries = append(entries, OutputSHA1Entry{
			SHA1:      f.SHA1,
			DstPath:   rel,
			Name:      f.Name,
			SizeBytes: f.Size,
		})
	}
	indexed, err := s.store.UpsertOutputSHA1Index(ctx, outCID, entries)
	if err != nil {
		return OutputIndexSyncResponse{}, err
	}
	return OutputIndexSyncResponse{
		OutputRootCID: outCID,
		ScannedFiles:  len(snap.Files),
		IndexedSHA1:   indexed,
		SyncedAt:      time.Now().Unix(),
	}, nil
}

func (s *Service) ListArkSources(ctx context.Context) ([]ArkSourceOption, error) {
	recs, err := s.ark.ListSources(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ArkSourceOption, 0, len(recs))
	for _, r := range recs {
		var cfg struct {
			CID  string `json:"cid"`
			Path string `json:"path"`
		}
		_ = json.Unmarshal([]byte(r.ConfigJSON), &cfg)
		detail := strings.TrimSpace(cfg.Path)
		if r.Kind == "cloud" {
			detail = strings.TrimSpace(cfg.CID)
		} else if detail == "" {
			detail = strings.TrimSpace(cfg.CID)
		}
		out = append(out, ArkSourceOption{
			ID:      r.ID,
			Name:    r.Name,
			Type:    r.Kind,
			Detail:  detail,
			Enabled: r.Enabled,
		})
	}
	return out, nil
}
