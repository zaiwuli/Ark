package pipeline

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/zaiwuli/Ark/internal/p115"
	"github.com/zaiwuli/Ark/internal/store"
)

const csvUndoSettingKey = "organizer.csv_undo"

// Overridable in tests so unit tests don't sleep between batches.
var csvExecBatchDelay = 350 * time.Millisecond

var (
	ErrInvalidCSVRequest = errors.New("INVALID_CSV_REQUEST")
	ErrNoCSVUndoLog      = errors.New("NO_CSV_UNDO_LOG")
)

type CenterExecCSVItem struct {
	ActionType string `json:"action_type"`       // file_move | folder_move | cleanup | delete | 待清理 | 待删除
	SrcPath    string `json:"src_path"`          // relative path under root_cid (or snapshot target)
	DstPath    string `json:"dst_path"`          // target relative path under root_cid
	FID        string `json:"fid,omitempty"`     // optional 115 FID/CID (preferred when provided)
	SrcCID     string `json:"src_cid,omitempty"` // optional original parent CID hint for undo log
}

type CenterExecCSVRequest struct {
	RootCID string              `json:"root_cid"`
	DryRun  bool                `json:"dry_run"`
	Items   []CenterExecCSVItem `json:"items"`
}

type CSVUndoEntry struct {
	ActionType string `json:"action_type"`
	FID        string `json:"fid"`
	OldParent  string `json:"old_parent_cid"`
	OldName    string `json:"old_name"`
	NewParent  string `json:"new_parent_cid"`
	NewName    string `json:"new_name"`
	Moved      bool   `json:"moved"`
	Renamed    bool   `json:"renamed"`
}

type CSVUndoLog struct {
	JobID     string         `json:"job_id"`
	RootCID   string         `json:"root_cid"`
	CreatedAt int64          `json:"created_at"`
	Entries   []CSVUndoEntry `json:"entries"`
}

// StartCenterExecCSV starts an asynchronous 115 cloud batch move/rename job from external CSV items.
func (s *Service) StartCenterExecCSV(req CenterExecCSVRequest) (string, error) {
	req.RootCID = strings.TrimSpace(req.RootCID)
	if req.RootCID == "" || len(req.Items) == 0 {
		return "", ErrInvalidCSVRequest
	}
	cloud, _ := s.snapshotCloud()
	if cloud == nil {
		return "", ErrP115NotConfigured
	}
	if s.center == nil {
		s.center = newOrganizeCenter()
	}

	s.center.mu.Lock()
	if s.center.state.Status == "running" {
		s.center.mu.Unlock()
		return "", errors.New("ORGANIZE_JOB_BUSY")
	}
	jobID := store.NewID("org")
	jobCtx, cancel := context.WithCancel(context.Background())
	s.center.cancel = cancel
	s.center.state.JobID = jobID
	s.center.state.Mode = "exec_csv"
	s.center.state.Status = "running"
	s.center.state.ProgressCur = 0
	s.center.state.ProgressTotal = len(req.Items)
	s.center.state.Error = ""
	s.center.state.Result = nil
	s.center.state.StartedAt = time.Now().Unix()
	s.center.state.FinishedAt = 0
	if req.DryRun {
		s.center.state.StageLabel = fmt.Sprintf("[预演] 准备校验 %d 条 CSV 指令…", len(req.Items))
		s.center.addLogLocked(fmt.Sprintf("[DRY RUN] 开始校验 %d 条 CSV 指令（root_cid=%s）", len(req.Items), req.RootCID))
	} else {
		s.center.state.StageLabel = fmt.Sprintf("准备执行 %d 条 CSV 指令…", len(req.Items))
		s.center.addLogLocked(fmt.Sprintf("开始按 CSV 批量执行 %d 条 115 整理指令（root_cid=%s）", len(req.Items), req.RootCID))
	}
	s.center.mu.Unlock()

	itemsCopy := append([]CenterExecCSVItem(nil), req.Items...)
	req.Items = itemsCopy
	go s.runCenterExecCSVJob(jobCtx, jobID, req, cloud)
	return jobID, nil
}

// LastCSVUndoLog returns the most recent persisted CSV execution undo log.
func (s *Service) LastCSVUndoLog(ctx context.Context) (*CSVUndoLog, error) {
	if s.center != nil {
		s.center.mu.Lock()
		if s.center.lastCSVUndo != nil && len(s.center.lastCSVUndo.Entries) > 0 {
			cp := *s.center.lastCSVUndo
			cp.Entries = append([]CSVUndoEntry(nil), s.center.lastCSVUndo.Entries...)
			s.center.mu.Unlock()
			return &cp, nil
		}
		s.center.mu.Unlock()
	}
	var saved CSVUndoLog
	found, err := s.store.GetSetting(ctx, csvUndoSettingKey, &saved)
	if err != nil {
		return nil, err
	}
	if !found || len(saved.Entries) == 0 {
		return nil, ErrNoCSVUndoLog
	}
	return &saved, nil
}

// StartCenterRollbackCSV starts an async rollback job reversing the last CSV batch execution.
func (s *Service) StartCenterRollbackCSV(ctx context.Context) (string, error) {
	cloud, _ := s.snapshotCloud()
	if cloud == nil {
		return "", ErrP115NotConfigured
	}
	undoLog, err := s.LastCSVUndoLog(ctx)
	if err != nil {
		return "", err
	}
	if s.center == nil {
		s.center = newOrganizeCenter()
	}

	s.center.mu.Lock()
	if s.center.state.Status == "running" {
		s.center.mu.Unlock()
		return "", errors.New("ORGANIZE_JOB_BUSY")
	}
	jobID := store.NewID("org")
	jobCtx, cancel := context.WithCancel(context.Background())
	s.center.cancel = cancel
	s.center.state.JobID = jobID
	s.center.state.Mode = "rollback_csv"
	s.center.state.Status = "running"
	s.center.state.ProgressCur = 0
	s.center.state.ProgressTotal = len(undoLog.Entries)
	s.center.state.Error = ""
	s.center.state.Result = nil
	s.center.state.StartedAt = time.Now().Unix()
	s.center.state.FinishedAt = 0
	s.center.state.StageLabel = fmt.Sprintf("准备回滚 %d 条 CSV 变更…", len(undoLog.Entries))
	s.center.addLogLocked(fmt.Sprintf("开始回滚上次 CSV 任务 %s（共 %d 条记录）", undoLog.JobID, len(undoLog.Entries)))
	s.center.mu.Unlock()

	go s.runCenterRollbackCSVJob(jobCtx, jobID, undoLog, cloud)
	return jobID, nil
}

type snapNodeMeta struct {
	FID       string
	ParentCID string
	Name      string
	IsDir     bool
}

func (s *Service) buildSnapshotLookup() (byFID map[string]snapNodeMeta, byRel map[string]snapNodeMeta) {
	byFID = make(map[string]snapNodeMeta)
	byRel = make(map[string]snapNodeMeta)
	if s.center == nil {
		return byFID, byRel
	}
	s.center.mu.Lock()
	snap := s.center.treeSnap
	if snap == nil {
		s.center.mu.Unlock()
		return byFID, byRel
	}
	for i := range snap.Targets {
		ts := &snap.Targets[i]
		if ts.Target.Kind != "cloud" {
			continue
		}
		dirByFID := make(map[string]SnapshotDir, len(ts.Dirs))
		for _, d := range ts.Dirs {
			if d.FID != "" {
				dirByFID[d.FID] = d
			}
		}
		for _, d := range ts.Dirs {
			if d.FID == "" {
				continue
			}
			m := snapNodeMeta{FID: d.FID, ParentCID: d.ParentCID, Name: d.Name, IsDir: true}
			byFID[d.FID] = m
			rel := buildCloudRelPath(ts.Target.CID, d.ParentCID, d.Name, dirByFID)
			byRel[rel] = m
		}
		for _, f := range ts.Files {
			if f.FID == "" {
				continue
			}
			pcid := f.ParentCID
			if pcid == "" {
				pcid = ts.Target.CID
			}
			m := snapNodeMeta{FID: f.FID, ParentCID: pcid, Name: f.Name, IsDir: false}
			byFID[f.FID] = m
			rel := buildCloudRelPath(ts.Target.CID, f.ParentCID, f.Name, dirByFID)
			byRel[rel] = m
		}
	}
	s.center.mu.Unlock()
	return byFID, byRel
}

func splitCleanRelPath(raw string) ([]string, bool) {
	raw = strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	raw = strings.Trim(raw, "/")
	if raw == "" {
		return nil, true
	}
	parts := strings.Split(raw, "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || p == "." {
			continue
		}
		if p == ".." {
			return nil, false
		}
		out = append(out, p)
	}
	return out, true
}

func normalizeCSVAction(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "file_move":
		return "file_move", true
	case "folder_move":
		return "folder_move", true
	case "cleanup", "待清理":
		return "cleanup", true
	case "delete", "待删除":
		return "delete", true
	default:
		return "", false
	}
}

func sleepThrottle(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (s *Service) runCenterExecCSVJob(ctx context.Context, jobID string, req CenterExecCSVRequest, cloud p115.Port) {
	res := &CenterExecResult{}
	undoEntries := make([]CSVUndoEntry, 0, len(req.Items))
	dryMoveCount, dryRenameCount := 0, 0

	defer func() {
		if !req.DryRun && len(undoEntries) > 0 {
			uLog := &CSVUndoLog{
				JobID:     jobID,
				RootCID:   req.RootCID,
				CreatedAt: time.Now().Unix(),
				Entries:   undoEntries,
			}
			_ = s.store.SetSetting(context.Background(), csvUndoSettingKey, uLog, false)
			s.center.mu.Lock()
			s.center.lastCSVUndo = uLog
			s.center.state.UndoCSVCount = len(undoEntries)
			s.center.mu.Unlock()
		}

		s.center.mu.Lock()
		s.center.state.Result = res
		if s.center.state.JobID == jobID && s.center.state.Status == "running" {
			if ctx.Err() != nil {
				s.center.state.Status = "cancelled"
				s.center.state.StageLabel = "已停止 CSV 批量执行"
				s.center.addLogLocked("CSV 批量任务已中止。")
			} else if req.DryRun {
				s.center.state.Status = "done"
				s.center.state.StageLabel = fmt.Sprintf("[预演完成] 预计移动 %d · 改名 %d · 跳过 %d · 异常 %d",
					dryMoveCount, dryRenameCount, res.SkippedCount, res.FailedCount)
				s.center.addLogLocked(s.center.state.StageLabel)
			} else {
				s.center.state.Status = "done"
				s.center.state.StageLabel = fmt.Sprintf("CSV 执行完成：移动 %d · 改名 %d · 跳过 %d · 失败 %d（可回滚 %d 条）",
					res.MovedCount, res.RenamedCount, res.SkippedCount, res.FailedCount, len(undoEntries))
				s.center.addLogLocked(s.center.state.StageLabel)
			}
		}
		s.center.cancel = nil
		s.center.state.FinishedAt = time.Now().Unix()
		s.center.mu.Unlock()
	}()

	snapByFID, snapByRel := s.buildSnapshotLookup()
	dirListCache := make(map[string][]p115.CloudFile)
	listDirCached := func(cid string) ([]p115.CloudFile, error) {
		if files, ok := dirListCache[cid]; ok {
			return files, nil
		}
		files, err := listAllCloudFiles(ctx, cloud, cid)
		if err != nil {
			return nil, err
		}
		dirListCache[cid] = files
		return files, nil
	}

	resolveByPath := func(parts []string, action string) (snapNodeMeta, error) {
		curCID := req.RootCID
		for idx, seg := range parts {
			files, err := listDirCached(curCID)
			if err != nil {
				return snapNodeMeta{}, err
			}
			isLast := idx == len(parts)-1
			var match *p115.CloudFile
			for i := range files {
				f := &files[i]
				if f.Name != seg {
					continue
				}
				if !isLast {
					if f.IsDir {
						match = f
						break
					}
					continue
				}
				// Last segment: prefer dir for folder_move, file for file_move, either for cleanup/delete.
				if action == "folder_move" && f.IsDir {
					match = f
					break
				}
				if action == "file_move" && !f.IsDir {
					match = f
					break
				}
				if match == nil {
					match = f
				}
			}
			if match == nil {
				return snapNodeMeta{}, fmt.Errorf("未找到路径段 %q", seg)
			}
			if isLast {
				return snapNodeMeta{FID: match.FID, ParentCID: curCID, Name: match.Name, IsDir: match.IsDir}, nil
			}
			curCID = match.FID
		}
		return snapNodeMeta{}, errors.New("空路径")
	}

	type resolvedCSVOp struct {
		idx         int
		action      string
		srcPath     string
		fid         string
		origParent  string
		origName    string
		dstDirParts []string
		dstName     string
		dstPathDisp string
		dstCID      string
	}

	// Phase 1: Validate & resolve every item (zero writes).
	resolved := make([]resolvedCSVOp, 0, len(req.Items))
	for i, raw := range req.Items {
		if ctx.Err() != nil {
			return
		}
		act, ok := normalizeCSVAction(raw.ActionType)
		if !ok {
			res.FailedCount++
			res.Errors = append(res.Errors, fmt.Sprintf("第 %d 条：不支持的 action_type %q", i+1, raw.ActionType))
			continue
		}
		srcParts, srcOK := splitCleanRelPath(raw.SrcPath)
		dstParts, dstOK := splitCleanRelPath(raw.DstPath)
		if !srcOK || !dstOK {
			res.FailedCount++
			res.Errors = append(res.Errors, fmt.Sprintf("第 %d 条：路径包含非法段 '..'", i+1))
			continue
		}

		fid := strings.TrimSpace(raw.FID)
		origParent := strings.TrimSpace(raw.SrcCID)
		origName := ""
		if len(srcParts) > 0 {
			origName = srcParts[len(srcParts)-1]
		}
		normSrc := strings.Join(srcParts, "/")

		if fid != "" {
			if m, found := snapByFID[fid]; found {
				if origParent == "" {
					origParent = m.ParentCID
				}
				if origName == "" {
					origName = m.Name
				}
			} else if normSrc != "" {
				if m, found := snapByRel[normSrc]; found {
					if origParent == "" {
						origParent = m.ParentCID
					}
					if origName == "" {
						origName = m.Name
					}
				}
			}
		} else {
			if len(srcParts) == 0 {
				res.FailedCount++
				res.Errors = append(res.Errors, fmt.Sprintf("第 %d 条：fid 与 src_path 不能同时为空", i+1))
				continue
			}
			if m, found := snapByRel[normSrc]; found {
				fid = m.FID
				if origParent == "" {
					origParent = m.ParentCID
				}
				origName = m.Name
			} else {
				m, err := resolveByPath(srcParts, act)
				if err != nil {
					res.FailedCount++
					res.Errors = append(res.Errors, fmt.Sprintf("第 %d 条 (%s)：%s", i+1, normSrc, err.Error()))
					if isCloudScanFatalErr(err) {
						s.center.addLog("检测到 115 熔断/限流/认证异常，已停止解析。")
						return
					}
					continue
				}
				fid = m.FID
				if origParent == "" {
					origParent = m.ParentCID
				}
				origName = m.Name
			}
		}

		// Safe quarantine routing for cleanup/delete: NEVER permanently delete!
		if act == "cleanup" || act == "delete" {
			quarantine := "待清理"
			if act == "delete" {
				quarantine = "待删除"
			}
			if len(dstParts) == 0 {
				if origName == "" {
					res.FailedCount++
					res.Errors = append(res.Errors, fmt.Sprintf("第 %d 条：无法确定目标文件名", i+1))
					continue
				}
				dstParts = []string{quarantine, origName}
			} else if dstParts[0] != quarantine {
				dstParts = append([]string{quarantine}, dstParts...)
			} else if len(dstParts) == 1 && origName != "" {
				dstParts = append(dstParts, origName)
			}
		}

		if len(dstParts) == 0 {
			res.FailedCount++
			res.Errors = append(res.Errors, fmt.Sprintf("第 %d 条 (%s)：dst_path 不能为空", i+1, normSrc))
			continue
		}

		dstDirParts := dstParts[:len(dstParts)-1]
		dstName := dstParts[len(dstParts)-1]
		resolved = append(resolved, resolvedCSVOp{
			idx:         i,
			action:      act,
			srcPath:     normSrc,
			fid:         fid,
			origParent:  origParent,
			origName:    origName,
			dstDirParts: dstDirParts,
			dstName:     dstName,
			dstPathDisp: strings.Join(dstParts, "/"),
		})
	}

	if req.DryRun {
		for idx, op := range resolved {
			needRename := op.dstName != "" && op.origName != "" && op.dstName != op.origName
			needMove := len(op.dstDirParts) > 0 || (op.origParent != "" && op.origParent != req.RootCID) || op.origParent == ""
			if !needMove && !needRename {
				res.SkippedCount++
			} else {
				if needMove {
					dryMoveCount++
				}
				if needRename {
					dryRenameCount++
				}
			}
			s.center.setProgress(idx+1, len(req.Items), fmt.Sprintf("[预演] 已校验 %d/%d 条…", idx+1, len(req.Items)))
		}
		return
	}

	// Execute file moves & quarantine moves before folder moves; deepest folder moves first.
	sort.SliceStable(resolved, func(i, j int) bool {
		iFolder := resolved[i].action == "folder_move"
		jFolder := resolved[j].action == "folder_move"
		if iFolder != jFolder {
			return !iFolder
		}
		if iFolder && jFolder {
			return len(resolved[i].srcPath) > len(resolved[j].srcPath)
		}
		return resolved[i].idx < resolved[j].idx
	})

	// Phase 2: Ensure destination directories under root_cid with cross-batch folder CID cache.
	folderCache := make(map[string]string)
	s.center.mu.Lock()
	for k, v := range s.center.folderCache {
		folderCache[k] = v
	}
	s.center.mu.Unlock()
	defer func() {
		if len(folderCache) == 0 {
			return
		}
		s.center.mu.Lock()
		if s.center.folderCache == nil || len(s.center.folderCache) > 4096 {
			s.center.folderCache = make(map[string]string, len(folderCache))
		}
		for k, v := range folderCache {
			s.center.folderCache[k] = v
		}
		s.center.mu.Unlock()
	}()

	ensurePath := func(dirParts []string) (string, error) {
		curCID := req.RootCID
		for _, seg := range dirParts {
			ck := curCID + "/" + seg
			if cached, ok := folderCache[ck]; ok {
				curCID = cached
				continue
			}
			nextCID, err := cloud.EnsureFolder(ctx, curCID, seg)
			if err != nil {
				return "", err
			}
			folderCache[ck] = nextCID
			curCID = nextCID
		}
		return curCID, nil
	}

	// Group moves by dstCID only: 115 /files/move only needs target pid, so files from different
	// source folders heading to the same destination merge into one 50-item batch call.
	moveBatches := make(map[string][]*resolvedCSVOp)
	moveBatchOrder := make([]string, 0)
	renameOps := make([]*resolvedCSVOp, 0)
	undoByFID := make(map[string]int)

	recordUndo := func(op *resolvedCSVOp, moved, renamed bool) {
		if idx, exists := undoByFID[op.fid]; exists {
			if moved {
				undoEntries[idx].Moved = true
				undoEntries[idx].NewParent = op.dstCID
			}
			if renamed {
				undoEntries[idx].Renamed = true
				undoEntries[idx].NewName = op.dstName
			}
			return
		}
		undoByFID[op.fid] = len(undoEntries)
		newParent := op.origParent
		if moved {
			newParent = op.dstCID
		}
		newName := op.origName
		if renamed {
			newName = op.dstName
		}
		undoEntries = append(undoEntries, CSVUndoEntry{
			ActionType: op.action,
			FID:        op.fid,
			OldParent:  op.origParent,
			OldName:    op.origName,
			NewParent:  newParent,
			NewName:    newName,
			Moved:      moved,
			Renamed:    renamed,
		})
	}

	doneCount := res.FailedCount
	for i := range resolved {
		if ctx.Err() != nil {
			return
		}
		op := &resolved[i]
		dstCID, err := ensurePath(op.dstDirParts)
		if err != nil {
			res.FailedCount++
			res.Errors = append(res.Errors, op.dstPathDisp+": "+err.Error())
			s.center.addLog("创建 115 目标目录失败：" + op.dstPathDisp + "（" + err.Error() + "）")
			doneCount++
			if isCloudScanFatalErr(err) {
				s.center.addLog("检测到 115 熔断/限流/认证异常，已停止执行。")
				return
			}
			continue
		}
		op.dstCID = dstCID

		needMove := op.origParent == "" || op.dstCID != op.origParent
		needRename := op.dstName != "" && (op.origName == "" || op.dstName != op.origName)
		if !needMove && !needRename {
			res.SkippedCount++
			doneCount++
			continue
		}
		if needMove {
			if _, exists := moveBatches[op.dstCID]; !exists {
				moveBatchOrder = append(moveBatchOrder, op.dstCID)
			}
			moveBatches[op.dstCID] = append(moveBatches[op.dstCID], op)
		}
		if needRename {
			renameOps = append(renameOps, op)
		}
	}

	// Phase 3: Execute merged batch moves per dstCID with throttling.
	movedOK := make(map[string]bool)
	for bi, dstCID := range moveBatchOrder {
		if ctx.Err() != nil {
			return
		}
		if bi > 0 && !sleepThrottle(ctx, csvExecBatchDelay) {
			return
		}
		grp := moveBatches[dstCID]
		fids := make([]string, 0, len(grp))
		for _, op := range grp {
			fids = append(fids, op.fid)
		}
		dstLabel := strings.Join(grp[0].dstDirParts, "/")
		if dstLabel == "" {
			dstLabel = "root(" + req.RootCID + ")"
		}
		s.center.setProgress(doneCount, len(req.Items), fmt.Sprintf("批量移动 %d 项 → %s…", len(fids), dstLabel))
		if err := cloud.BatchMove(ctx, "", fids, dstCID); err != nil {
			res.FailedCount += len(grp)
			res.Errors = append(res.Errors, dstLabel+": "+err.Error())
			s.center.addLog(fmt.Sprintf("115 批量移动 %d 项失败：%s", len(fids), err.Error()))
			if isCloudScanFatalErr(err) {
				s.center.addLog("检测到 115 熔断/限流/认证异常，已停止后续批次。")
				return
			}
		} else {
			res.MovedCount += len(grp)
			for _, op := range grp {
				movedOK[op.fid] = true
				recordUndo(op, true, false)
			}
			s.center.addLog(fmt.Sprintf("115 批量移动成功：%d 项 → %s", len(fids), dstLabel))
		}
		doneCount += len(grp)
	}

	// Phase 4: Execute batch renames grouped by destination CID with throttling.
	if len(renameOps) > 0 {
		renGroups := make(map[string][]*resolvedCSVOp)
		renOrder := make([]string, 0)
		for _, op := range renameOps {
			// Skip rename if the item needed a move and that move failed.
			if (op.origParent == "" || op.dstCID != op.origParent) && !movedOK[op.fid] {
				continue
			}
			if _, exists := renGroups[op.dstCID]; !exists {
				renOrder = append(renOrder, op.dstCID)
			}
			renGroups[op.dstCID] = append(renGroups[op.dstCID], op)
		}
		for ri, cid := range renOrder {
			if ctx.Err() != nil {
				return
			}
			if (ri > 0 || len(moveBatchOrder) > 0) && !sleepThrottle(ctx, csvExecBatchDelay) {
				return
			}
			grp := renGroups[cid]
			renMap := make(map[string]string, len(grp))
			for _, op := range grp {
				renMap[op.fid] = op.dstName
			}
			s.center.setProgress(doneCount, len(req.Items), fmt.Sprintf("批量重命名 %d 项…", len(renMap)))
			if err := cloud.BatchRename(ctx, cid, renMap); err != nil {
				res.FailedCount += len(grp)
				res.Errors = append(res.Errors, "rename("+cid+"): "+err.Error())
				s.center.addLog(fmt.Sprintf("115 批量重命名 %d 项失败：%s", len(renMap), err.Error()))
				if isCloudScanFatalErr(err) {
					s.center.addLog("检测到 115 熔断/限流/认证异常，已停止后续重命名。")
					return
				}
			} else {
				res.RenamedCount += len(grp)
				for _, op := range grp {
					recordUndo(op, false, true)
				}
				s.center.addLog(fmt.Sprintf("115 批量重命名成功：%d 项", len(renMap)))
			}
		}
	}
}

func (s *Service) runCenterRollbackCSVJob(ctx context.Context, jobID string, undoLog *CSVUndoLog, cloud p115.Port) {
	res := &CenterExecResult{}
	defer func() {
		s.center.mu.Lock()
		s.center.state.Result = res
		if s.center.state.JobID == jobID && s.center.state.Status == "running" {
			if ctx.Err() != nil {
				s.center.state.Status = "cancelled"
				s.center.state.StageLabel = "已停止回滚"
			} else {
				s.center.state.Status = "done"
				s.center.state.StageLabel = fmt.Sprintf("回滚完成：移回 %d · 恢复原名 %d · 跳过 %d · 失败 %d",
					res.MovedCount, res.RenamedCount, res.SkippedCount, res.FailedCount)
				s.center.addLogLocked(s.center.state.StageLabel)
			}
		}
		s.center.cancel = nil
		s.center.state.FinishedAt = time.Now().Unix()
		s.center.mu.Unlock()
	}()

	// Reverse order: 1) rename back (NewName -> OldName), 2) move back (NewParent -> OldParent).
	renGroups := make(map[string]map[string]string)
	renOrder := make([]string, 0)
	for i := len(undoLog.Entries) - 1; i >= 0; i-- {
		e := undoLog.Entries[i]
		if !e.Renamed || e.OldName == "" || e.OldName == e.NewName {
			continue
		}
		if _, ok := renGroups[e.NewParent]; !ok {
			renGroups[e.NewParent] = make(map[string]string)
			renOrder = append(renOrder, e.NewParent)
		}
		renGroups[e.NewParent][e.FID] = e.OldName
	}

	done := 0
	for ri, parentCID := range renOrder {
		if ctx.Err() != nil {
			return
		}
		if ri > 0 && !sleepThrottle(ctx, csvExecBatchDelay) {
			return
		}
		renMap := renGroups[parentCID]
		s.center.setProgress(done, len(undoLog.Entries), fmt.Sprintf("回滚重命名 %d 项…", len(renMap)))
		if err := cloud.BatchRename(ctx, parentCID, renMap); err != nil {
			res.FailedCount += len(renMap)
			res.Errors = append(res.Errors, "rollback-rename: "+err.Error())
			s.center.addLog(fmt.Sprintf("回滚重命名 %d 项失败：%s", len(renMap), err.Error()))
			if isCloudScanFatalErr(err) {
				return
			}
		} else {
			res.RenamedCount += len(renMap)
			s.center.addLog(fmt.Sprintf("已恢复原名：%d 项", len(renMap)))
		}
	}

	moveGroups := make(map[string][]string)
	moveOrder := make([]string, 0)
	for i := len(undoLog.Entries) - 1; i >= 0; i-- {
		e := undoLog.Entries[i]
		if !e.Moved {
			continue
		}
		if e.OldParent == "" {
			res.SkippedCount++
			s.center.addLog(fmt.Sprintf("跳过移回 %s（缺少原父目录 CID）", e.FID))
			continue
		}
		if e.OldParent == e.NewParent {
			continue
		}
		if _, ok := moveGroups[e.OldParent]; !ok {
			moveOrder = append(moveOrder, e.OldParent)
		}
		moveGroups[e.OldParent] = append(moveGroups[e.OldParent], e.FID)
	}

	for mi, oldParent := range moveOrder {
		if ctx.Err() != nil {
			return
		}
		if (mi > 0 || len(renOrder) > 0) && !sleepThrottle(ctx, csvExecBatchDelay) {
			return
		}
		fids := moveGroups[oldParent]
		s.center.setProgress(done, len(undoLog.Entries), fmt.Sprintf("回滚移回 %d 项 → %s…", len(fids), oldParent))
		if err := cloud.BatchMove(ctx, "", fids, oldParent); err != nil {
			res.FailedCount += len(fids)
			res.Errors = append(res.Errors, "rollback-move: "+err.Error())
			s.center.addLog(fmt.Sprintf("回滚移回 %d 项失败：%s", len(fids), err.Error()))
			if isCloudScanFatalErr(err) {
				return
			}
		} else {
			res.MovedCount += len(fids)
			s.center.addLog(fmt.Sprintf("已移回原目录 %s：%d 项", oldParent, len(fids)))
		}
		done += len(fids)
	}
}
