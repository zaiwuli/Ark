package archiver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zaiwuli/Ark/internal/store"
)

func TestCleanNameAC06(t *testing.T) {
	cfg := DefaultRuleConfig()
	got := CleanName("www.98T.la@高质酒店偷拍新片推荐2026-08-12【今日8-12】测试 (1).mp4", false, "", cfg.StripPrefixes)
	want := "2026-08-12测试.mp4"
	if got != want {
		t.Fatalf("CleanName got %q, want %q", got, want)
	}

	gotNum := CleanName("IMG_5915.mp4", false, "2026-10", cfg.StripPrefixes)
	if gotNum != "2026-10IMG_5915.mp4" && gotNum != "2026-10.mp4" {
		// When meaningless stem is dropped with hintYM, it becomes 2026-10.mp4
		t.Fatalf("unexpected cleaned meaningless name: %q", gotNum)
	}
	if gotNum != "2026-10.mp4" {
		t.Fatalf("expected 2026-10.mp4, got %q", gotNum)
	}
}

func TestComputePlanAC03ToAC07(t *testing.T) {
	cfg := DefaultRuleConfig()
	snap := &SnapshotExport{
		Files: []SnapshotExportFile{
			// AC-03: pre-2020 -> 待删除/2020年前旧资源/ (delete), 2020-01-01 -> 酒店偷拍/2020年/2020-01/
			{FID: "f_2019", CID: "root", RelPath: "2019-12-31旧片.mp4", Name: "2019-12-31旧片.mp4", Size: 500 << 20, SHA1: "s1"},
			{FID: "f_2020", CID: "root", RelPath: "2020-01-01新片.mp4", Name: "2020-01-01新片.mp4", Size: 500 << 20, SHA1: "s2"},
			// AC-04: undated 3-way split
			{FID: "f_ud1", CID: "root", RelPath: "酒店大堂偷拍实录.mp4", Name: "酒店大堂偷拍实录.mp4", Size: 300 << 20, SHA1: "s3"},
			{FID: "f_ud2", CID: "root", RelPath: "5_12345678_part1.mp4", Name: "5_12345678_part1.mp4", Size: 300 << 20, SHA1: "s4"},
			{FID: "f_ud3", CID: "root", RelPath: "5_12345678_part2.mp4", Name: "5_12345678_part2.mp4", Size: 300 << 20, SHA1: "s5"},
			{FID: "f_ud4", CID: "root", RelPath: "267.mp4", Name: "267.mp4", Size: 300 << 20, SHA1: "s6"},
			// AC-04: cross-month collection must NOT be split
			{FID: "f_cm1", CID: "cid_cm", RelPath: "跨月合集/2026-09-30第一场.mp4", Name: "2026-09-30第一场.mp4", Size: 300 << 20, SHA1: "s7"},
			{FID: "f_cm2", CID: "cid_cm", RelPath: "跨月合集/2026-10-01第二场.mp4", Name: "2026-10-01第二场.mp4", Size: 300 << 20, SHA1: "s8"},
			// AC-05: single-video shell folder + 1 ad.xlsx -> video file_move, ad + shell trash
			{FID: "f_sh1", CID: "cid_sh", RelPath: "2026-05-01外壳标题/video.mp4", Name: "video.mp4", Size: 300 << 20, SHA1: "s9"},
			{FID: "f_sh2", CID: "cid_sh", RelPath: "2026-05-01外壳标题/广告.xlsx", Name: "广告.xlsx", Size: 1024, SHA1: "s10"},
			// AC-07: author priority over hotel
			{FID: "f_au", CID: "root", RelPath: "唐伯虎酒店约拍.mp4", Name: "唐伯虎酒店约拍.mp4", Size: 400 << 20, SHA1: "s11"},
		},
	}

	items := ComputePlan("pln_test", "root", snap, cfg, map[string]bool{}, ActiveLockInfo{})
	byFID := make(map[string]PlanItem)
	for _, it := range items {
		byFID[it.FID] = it
	}

	if it := byFID["f_2019"]; it.Category != CatDelete || it.ActionType != "delete" || !strings.HasPrefix(it.DstPath, "待删除/2020年前旧资源/") {
		t.Fatalf("AC-03 pre-2020 failed: %+v", it)
	}
	if it := byFID["f_2020"]; it.Category != CatHotel || !strings.HasPrefix(it.DstPath, "酒店偷拍/2020年/2020-01/") {
		t.Fatalf("AC-03 2020-01 failed: %+v", it)
	}
	if it := byFID["f_ud1"]; !it.ReviewRequired || it.ReviewReason != "undated_desc" {
		t.Fatalf("AC-04 undated_desc failed: %+v", it)
	}
	if it := byFID["f_ud2"]; !it.ReviewRequired || it.ReviewReason != "undated_batch" {
		t.Fatalf("AC-04 undated_batch failed: %+v", it)
	}
	if it := byFID["f_ud4"]; !it.ReviewRequired || it.ReviewReason != "undated_seq" {
		t.Fatalf("AC-04 undated_seq failed: %+v", it)
	}
	if it := byFID["cid_cm"]; it.ActionType != "folder_move" || !strings.HasPrefix(it.DstPath, "酒店偷拍/2026年/") {
		t.Fatalf("AC-04 cross-month collection failed: %+v", it)
	}
	if _, split := byFID["f_cm1"]; split {
		t.Fatalf("AC-04 cross-month collection should not emit child file_move")
	}
	if it := byFID["f_sh1"]; it.ActionType != "file_move" || it.DstPath != "酒店偷拍/2026年/2026-05/2026-05-01外壳标题.mp4" {
		t.Fatalf("AC-05 single-video shell unwrap failed: %+v", it)
	}
	if it := byFID["f_sh2"]; it.ActionType != "trash" || it.Rollbackable {
		t.Fatalf("AC-05 ad xlsx should be trash: %+v", it)
	}
	if it := byFID["cid_sh"]; it.ActionType != "trash" || !it.IsDir {
		t.Fatalf("AC-05 empty shell folder should be trash: %+v", it)
	}
	if it := byFID["f_au"]; it.Category != CatAuthor || it.SubBucket != "唐伯虎" {
		t.Fatalf("AC-07 author priority failed: %+v", it)
	}
}

func TestComputePlan10kPerformanceAC11(t *testing.T) {
	files := make([]SnapshotExportFile, 10000)
	for i := 0; i < 10000; i++ {
		files[i] = SnapshotExportFile{
			FID:     fmt.Sprintf("fid_%d", i),
			CID:     "root",
			RelPath: fmt.Sprintf("2026-07-%02d测试视频%d.mp4", (i%28)+1, i),
			Name:    fmt.Sprintf("2026-07-%02d测试视频%d.mp4", (i%28)+1, i),
			Size:    300 << 20,
			SHA1:    fmt.Sprintf("sha_%d", i),
		}
	}
	start := time.Now()
	items := ComputePlan("pln_perf", "root", &SnapshotExport{Files: files}, DefaultRuleConfig(), nil, ActiveLockInfo{})
	elapsed := time.Since(start)
	if len(items) != 10000 {
		t.Fatalf("expected 10000 items, got %d", len(items))
	}
	if elapsed > 3*time.Second {
		t.Fatalf("10k ComputePlan took %v (>3s)", elapsed)
	}
}

type mockP115 struct {
	mu           sync.Mutex
	deletedFIDs  []string
	renamedPairs []string
	movedPairs   []string
}

func (m *mockP115) BatchDelete(_ context.Context, _ string, fids []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deletedFIDs = append(m.deletedFIDs, fids...)
	return nil
}

func (m *mockP115) BatchMove(_ context.Context, _ string, fids []string, targetCID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, fid := range fids {
		m.movedPairs = append(m.movedPairs, fid+"->"+targetCID)
	}
	return nil
}

func (m *mockP115) BatchRename(_ context.Context, _ string, renames map[string]string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for fid, name := range renames {
		m.renamedPairs = append(m.renamedPairs, fid+"->"+name)
	}
	return nil
}

func TestReadArkDBCookieAndHTTPGuardrailsAC12ToAC14(t *testing.T) {
	tmp := t.TempDir()
	arkDBPath := filepath.Join(tmp, "ark.db")
	keyPath := filepath.Join(tmp, "secret.key")

	// Write encrypted p115.config into ark.db using Ark's store, then close it.
	arkSt, err := store.Open(arkDBPath, keyPath, "")
	if err != nil {
		t.Fatalf("open ark store: %v", err)
	}
	if err := arkSt.SetSetting(context.Background(), "p115.config", map[string]any{
		"enabled": true,
		"cookie":  "UID=123; CID=456; SEID=789",
	}, true); err != nil {
		t.Fatalf("set p115.config: %v", err)
	}
	_ = arkSt.Close()

	st, err := OpenStore(filepath.Join(tmp, "archiver.db"))
	if err != nil {
		t.Fatalf("open archiver store: %v", err)
	}
	defer func() { _ = st.Close() }()

	cookie, _, err := st.ReadArkP115Cookie(context.Background(), arkDBPath, keyPath, "")
	if err != nil || cookie != "UID=123; CID=456; SEID=789" {
		t.Fatalf("ReadArkP115Cookie failed: cookie=%q err=%v", cookie, err)
	}

	// Mock Ark 6656 server
	var (
		mu             sync.Mutex
		blacklisted    []string
		scanRefreshed  bool
		circuitOpen    bool
		execCSVCalled  int
	)
	arkSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case "/api/v1/status":
			_ = json.NewEncoder(w).Encode(map[string]any{"scheduler_paused": false})
		case "/api/v1/organizer/center/state":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "done"})
		case "/api/v1/settings/p115":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"enabled": true,
				"governor": map[string]any{"circuit_open": circuitOpen},
			})
		case "/api/v1/organizer/workbench/blacklist-sha1":
			var b struct{ SHA1 string `json:"sha1"` }
			_ = json.NewDecoder(r.Body).Decode(&b)
			blacklisted = append(blacklisted, b.SHA1)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		case "/api/v1/organizer/center/exec-csv":
			execCSVCalled++
			_ = json.NewEncoder(w).Encode(map[string]any{"job_id": "job_1"})
		case "/api/v1/organizer/center/exec-csv/undo-log":
			_ = json.NewEncoder(w).Encode(ArkCSVUndoLog{
				JobID: "job_1", RootCID: "root",
				Entries: []ArkCSVUndoEntry{{
					ActionType: "file_move", FID: "f_move", OldParent: "root", OldName: "2026-01-01a.mp4",
					NewParent: "cid_dst", NewName: "2026-01-01a.mp4", Moved: true,
				}},
			})
		case "/api/v1/organizer/center/scan":
			scanRefreshed = true
			_ = json.NewEncoder(w).Encode(map[string]any{"job_id": "scan_1", "status": "running"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer arkSrv.Close()

	cfg := Config{
		ListenAddr:  ":6657",
		ArkBaseURL:  arkSrv.URL,
		AccessToken: "secret-token",
		NoAuth:      false,
		DataDir:     tmp,
	}
	svc := NewService(cfg, st)
	svc.trashMinInterval = 0
	svc.trash1500Sleep = 0
	svc.snapshotRefreshLag = 0
	mp := &mockP115{}
	svc.p115Factory = func(_ context.Context) (P115Operator, error) { return mp, nil }

	sched := NewScheduler(svc, "Asia/Shanghai")
	srv := NewServer(cfg, svc, sched)
	h := srv.Handler()

	// Seed a plan with 1 trash, 1 move, 1 ark_locked
	now := time.Now().Unix()
	_ = st.CreatePlan(context.Background(), PlanSummary{
		ID: "pln_1", Name: "test", TargetKey: "sys:cloud:root", RootCID: "root",
		Status: "ready", CreatedAt: now, UpdatedAt: now,
	}, &SnapshotExport{}, []PlanItem{
		{ID: "i_trash", PlanID: "pln_1", ActionType: "trash", ExecPhase: 0, Category: CatCleanup, SrcPath: "ad.html", FID: "f_trash", SrcCID: "root", SHA1: "deadbeef", SizeBytes: 1024, Confidence: "high", DecisionStatus: "auto_ready", Rollbackable: false},
		{ID: "i_move", PlanID: "pln_1", ActionType: "file_move", ExecPhase: 3, Category: CatHotel, SrcPath: "2026-01-01a.mp4", DstPath: "酒店偷拍/2026年/2026-01/2026-01-01a.mp4", SuggestedDstPath: "酒店偷拍/2026年/2026-01/2026-01-01a.mp4", FID: "f_move", SrcCID: "root", Confidence: "high", DecisionStatus: "auto_ready", Rollbackable: true},
		{ID: "i_lock", PlanID: "pln_1", ActionType: "file_move", ExecPhase: 3, Category: CatHotel, SrcPath: "locked.mp4", DstPath: "x", FID: "f_lock", SrcCID: "root", Confidence: "high", DecisionStatus: "skipped", ArkLocked: true, Rollbackable: true},
	})

	// AC-12: auth required -> 401
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/plans", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// AC-12: cross-origin mutation without Bearer -> 403
	reqCORS := httptest.NewRequest(http.MethodPost, "/api/v1/plans/pln_1/execute", bytes.NewBufferString(`{"dry_run":true}`))
	reqCORS.Host = "127.0.0.1:6657"
	reqCORS.Header.Set("Origin", "http://evil.example.com")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, reqCORS)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 CROSS_ORIGIN_FORBIDDEN, got %d", rec.Code)
	}

	authedReq := func(method, path, body string) *http.Request {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer secret-token")
		req.Header.Set("Content-Type", "application/json")
		return req
	}

	// AC-12: path traversal -> 400
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, authedReq(http.MethodPatch, "/api/v1/plans/pln_1/items/i_move", `{"decision":"approve","custom_dst_path":"../etc/passwd"}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on .. traversal, got %d", rec.Code)
	}

	// AC-14: ark_locked -> 409 ITEM_ARK_LOCKED
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, authedReq(http.MethodPatch, "/api/v1/plans/pln_1/items/i_lock", `{"decision":"approve"}`))
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on ark_locked item, got %d", rec.Code)
	}

	// AC-09: dry_run=false before dry_run=true -> 409 DRY_RUN_REQUIRED
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/plans/pln_1/execute", `{"dry_run":false,"confirm_trash":true}`))
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 DRY_RUN_REQUIRED, got %d", rec.Code)
	}

	// Run dry_run=true
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/plans/pln_1/execute", `{"dry_run":true}`))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("dry_run start failed: %d %s", rec.Code, rec.Body.String())
	}
	time.Sleep(150 * time.Millisecond)

	// AC-13: trash without confirm_trash=true -> 422 TRASH_CONFIRM_REQUIRED
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/plans/pln_1/execute", `{"dry_run":false,"confirm_trash":false}`))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 TRASH_CONFIRM_REQUIRED, got %d %s", rec.Code, rec.Body.String())
	}

	// AC-14: circuit_open=true -> 409 ARK_P115_CIRCUIT_OPEN
	mu.Lock()
	circuitOpen = true
	mu.Unlock()
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/plans/pln_1/execute", `{"dry_run":false,"confirm_trash":true}`))
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 ARK_P115_CIRCUIT_OPEN, got %d", rec.Code)
	}
	mu.Lock()
	circuitOpen = false
	mu.Unlock()

	// Real execution with confirm_trash=true
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, authedReq(http.MethodPost, "/api/v1/plans/pln_1/execute", `{"dry_run":false,"confirm_trash":true}`))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("real exec failed: %d %s", rec.Code, rec.Body.String())
	}
	var execResp struct{ RunID string `json:"run_id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &execResp)
	time.Sleep(200 * time.Millisecond)

	// Verify AC-13 & AC-14 side effects
	mp.mu.Lock()
	deletedCount := len(mp.deletedFIDs)
	mp.mu.Unlock()
	if deletedCount != 1 || mp.deletedFIDs[0] != "f_trash" {
		t.Fatalf("expected f_trash deleted via BatchDelete, got %v", mp.deletedFIDs)
	}

	audits, err := st.ListTrashAudit(context.Background(), execResp.RunID)
	if err != nil || len(audits) != 1 || audits[0].FID != "f_trash" {
		t.Fatalf("expected 1 trash audit entry, got %+v err=%v", audits, err)
	}
	undoBatches, err := st.ListUndoBatchesDesc(context.Background(), execResp.RunID)
	if err != nil || len(undoBatches) != 1 {
		t.Fatalf("expected 1 undo batch (without trash), got %d err=%v", len(undoBatches), err)
	}

	mu.Lock()
	if len(blacklisted) != 1 || blacklisted[0] != "deadbeef" {
		t.Fatalf("expected sha1 deadbeef synced to Ark blacklist, got %v", blacklisted)
	}
	if !scanRefreshed {
		t.Fatalf("expected post-exec Ark center/scan force_refresh")
	}
	mu.Unlock()
}

func TestV11DynamicCategoriesAC16AndLegacyIgnore(t *testing.T) {
	tmp := t.TempDir()
	st, err := OpenStore(filepath.Join(tmp, "archiver.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()

	// Simulate legacy DB row containing removed ai_assist field -> must load cleanly.
	_, err = st.db.Exec(`INSERT INTO settings(key, value_json, updated_at) VALUES('rules', '{"delete_before_year":2020,"ai_assist":{"enabled":true,"api_key":"old"}}', 1)`)
	if err != nil {
		t.Fatalf("seed legacy rules: %v", err)
	}
	loaded, err := st.GetRules(context.Background())
	if err != nil || len(loaded.Categories) != 6 {
		t.Fatalf("legacy rules migration failed: err=%v cats=%d", err, len(loaded.Categories))
	}

	cfg := Config{ListenAddr: ":6657", ArkBaseURL: "http://127.0.0.1:6656", NoAuth: true, DataDir: tmp}
	svc := NewService(cfg, st)
	srv := NewServer(cfg, svc, NewScheduler(svc, "Asia/Shanghai"))
	h := srv.Handler()

	// Add custom category "工作文档" via PUT /api/v1/rules
	rulesPayload := DefaultRuleConfig()
	rulesPayload.Categories = append(rulesPayload.Categories, CategoryRule{
		ID: "cat_work", Name: "工作文档", TargetPath: "工作文档",
		Mode: "keyword_sub", DefaultAction: "file_move",
		Keywords: []string{"合同", "发票"}, Extensions: []string{".pdf"},
		Priority: 15, Enabled: true,
	})
	b, _ := json.Marshal(rulesPayload)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/rules", bytes.NewReader(b)))
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/v1/rules failed: %d %s", rec.Code, rec.Body.String())
	}

	now := time.Now().Unix()
	_ = st.CreatePlan(context.Background(), PlanSummary{
		ID: "pln_v11", Name: "v11", TargetKey: "sys:cloud:root", RootCID: "root",
		Status: "ready", CreatedAt: now, UpdatedAt: now,
	}, &SnapshotExport{
		Files: []SnapshotExportFile{
			{FID: "f_doc", CID: "root", RelPath: "2026-08-01项目合同.pdf", Name: "2026-08-01项目合同.pdf", Size: 1024, SHA1: "sdoc"},
		},
	}, nil)

	// AC-16: Recompute picks up custom category "工作文档"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/plans/pln_v11/recompute", bytes.NewBufferString(`{}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("recompute failed: %d %s", rec.Code, rec.Body.String())
	}
	var recomputed PlanSummary
	_ = json.Unmarshal(rec.Body.Bytes(), &recomputed)
	if recomputed.CategoryCounts["工作文档"] != 1 {
		t.Fatalf("AC-16 expected 1 item in 工作文档, got %+v", recomputed.CategoryCounts)
	}

	// AC-16: POST /api/v1/rules/reset-categories restores 6 defaults
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/rules/reset-categories", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("reset-categories failed: %d", rec.Code)
	}
	var resetCfg RuleConfig
	_ = json.Unmarshal(rec.Body.Bytes(), &resetCfg)
	if len(resetCfg.Categories) != 6 {
		t.Fatalf("AC-16 reset-categories unexpected result: cats=%d", len(resetCfg.Categories))
	}
}

func TestV12PromptExportAndAIImportAC19(t *testing.T) {
	tmp := t.TempDir()
	st, err := OpenStore(filepath.Join(tmp, "archiver.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()

	cfg := Config{ListenAddr: ":6657", ArkBaseURL: "http://127.0.0.1:6656", NoAuth: true, DataDir: tmp}
	svc := NewService(cfg, st)
	srv := NewServer(cfg, svc, NewScheduler(svc, "Asia/Shanghai"))
	h := srv.Handler()

	// 1. _rules pure prompt export
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/plans/_rules/ai-prompt", bytes.NewBufferString(`{"user_note":"增加户外分类"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("_rules ai-prompt failed: %d %s", rec.Code, rec.Body.String())
	}
	var pResp AIPromptExportResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &pResp)
	if pResp.ItemCount != 0 || pResp.RuleCategoryCount != 6 || !strings.Contains(pResp.Prompt, "增加户外分类") {
		t.Fatalf("unexpected _rules prompt resp: %+v", pResp)
	}

	// Seed a plan with 1 pending item, 1 custom-matchable item, and 1 ark_locked item
	now := time.Now().Unix()
	_ = st.CreatePlan(context.Background(), PlanSummary{
		ID: "pln_v12", Name: "v12", TargetKey: "sys:cloud:root", RootCID: "root",
		Status: "ready", CreatedAt: now, UpdatedAt: now,
	}, &SnapshotExport{
		Files: []SnapshotExportFile{
			{FID: "f_1", CID: "root", RelPath: "露营日记.mp4", Name: "露营日记.mp4", Size: 300 << 20, SHA1: "s1"},
			{FID: "f_lock", CID: "root", RelPath: "locked.mp4", Name: "locked.mp4", Size: 300 << 20, SHA1: "s2"},
		},
	}, []PlanItem{
		{ID: "i_1", PlanID: "pln_v12", ActionType: "file_move", ExecPhase: 3, Category: CatHotel, SrcPath: "露营日记.mp4", DstPath: "酒店偷拍/未标注日期/未标注年份_有文字描述/露营日记.mp4", SuggestedDstPath: "酒店偷拍/未标注日期/未标注年份_有文字描述/露营日记.mp4", FID: "f_1", SrcCID: "root", Confidence: "low", ReviewRequired: true, ReviewReason: "undated_desc", DecisionStatus: "pending_review", Rollbackable: true},
		{ID: "i_lock", PlanID: "pln_v12", ActionType: "file_move", ExecPhase: 3, Category: CatHotel, SrcPath: "locked.mp4", DstPath: "x", FID: "f_lock", SrcCID: "root", Confidence: "low", ReviewRequired: true, ReviewReason: "undated_desc", DecisionStatus: "skipped", ArkLocked: true, Rollbackable: true},
	})

	// 2. Plan prompt export skips ark_locked
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/plans/pln_v12/ai-prompt", bytes.NewBufferString(`{}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("plan ai-prompt failed: %d", rec.Code)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &pResp)
	if pResp.ItemCount != 1 || strings.Contains(pResp.Prompt, "i_lock") || !strings.Contains(pResp.Prompt, "i_1") {
		t.Fatalf("expected 1 non-locked item in prompt, got count=%d", pResp.ItemCount)
	}

	// 3. Invalid JSON -> 400 INVALID_AI_JSON
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/plans/pln_v12/ai-import", bytes.NewBufferString(`{"raw_text":"not json at all","dry_run":true}`)))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "INVALID_AI_JSON") {
		t.Fatalf("expected 400 INVALID_AI_JSON, got %d %s", rec.Code, rec.Body.String())
	}

	// 4. dry_run=true with markdown fences + valid + blocked items & rules
	rawMarkdown := "```json\n" + `{
  "rule_changes": [
    {"op":"add_category","category":"户外纪录","target_path":"户外纪录","mode":"keyword_sub","default_action":"file_move","priority":25,"values":["露营","徒步"]},
    {"op":"add_keywords","category":"大神约拍与私拍泄密","sub_folder":"唐伯虎","values":["新别名"]},
    {"op":"add_strip_prefixes","values":["最新精选"]},
    {"op":"add_category","category":"恶意直删","target_path":"恶意直删","default_action":"trash"},
    {"op":"add_category","category":"越权路径","target_path":"../etc"},
    {"op":"delete_category","category":"过渡待定"}
  ],
  "item_suggestions": [
    {"item_id":"i_1","category":"户外纪录","sub_bucket":"","suggested_name":"2026-10-01露营日记.mp4","confidence":0.95,"reason":"同批新增分类"},
    {"item_id":"i_lock","category":"户外纪录","suggested_name":"locked.mp4","confidence":0.8,"reason":"locked"},
    {"item_id":"i_1","category":"待清理","suggested_name":"bad.mp4","confidence":0.9,"reason":"trash blocked"},
    {"item_id":"i_1","category":"户外纪录","suggested_name":"../escape.mp4","confidence":0.9,"reason":"traversal blocked"}
  ]
}` + "\n```"

	reqBody, _ := json.Marshal(map[string]any{"raw_text": rawMarkdown, "dry_run": true})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/plans/pln_v12/ai-import", bytes.NewReader(reqBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("dry_run ai-import failed: %d %s", rec.Code, rec.Body.String())
	}
	var impResp AIImportResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &impResp)
	if !impResp.DryRun || impResp.Applied || impResp.ValidRuleCount != 3 || impResp.BlockedRuleCount != 3 || impResp.ValidItemCount != 1 || impResp.BlockedItemCount != 3 {
		t.Fatalf("unexpected dry_run diff counts: %+v", impResp)
	}

	// Verify dry_run did NOT persist rules or ai_suggestion
	rulesAfterDry, _ := st.GetRules(context.Background())
	if len(rulesAfterDry.Categories) != 6 {
		t.Fatalf("dry_run should not persist rules, got %d categories", len(rulesAfterDry.Categories))
	}

	// 5. dry_run=false + recompute_after_rules=true
	reqApply, _ := json.Marshal(map[string]any{"raw_text": rawMarkdown, "dry_run": false, "recompute_after_rules": true})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/plans/pln_v12/ai-import", bytes.NewReader(reqApply)))
	if rec.Code != http.StatusOK {
		t.Fatalf("apply ai-import failed: %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &impResp)
	if !impResp.Applied || !impResp.Recomputed || impResp.Plan == nil || impResp.Plan.CategoryCounts["户外纪录"] != 1 {
		t.Fatalf("expected applied + recomputed with 户外纪录=1, got %+v", impResp)
	}
}

func TestV13RemoveDirectAIAndPromptFromCIDAC21AC22(t *testing.T) {
	tmp := t.TempDir()
	st, err := OpenStore(filepath.Join(tmp, "archiver.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()

	var tempCreated, tempDeleted, scanCalled bool
	arkSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/organizer/center/state":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "done"})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/settings/p115":
			_ = json.NewEncoder(w).Encode(map[string]any{"enabled": true, "governor": map[string]any{"circuit_open": false}})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/organizer/targets":
			tempCreated = true
			_ = json.NewEncoder(w).Encode(map[string]any{"item": map[string]any{"id": "ot_tmp_1", "name": "tmp_sample_999", "kind": "cloud", "target": "999", "depth": 4}})
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/organizer/targets/ot_tmp_1":
			tempDeleted = true
			_ = json.NewEncoder(w).Encode(map[string]any{"deleted": true})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/organizer/center/scan":
			scanCalled = true
			_ = json.NewEncoder(w).Encode(map[string]any{"job_id": "scan_1", "status": "running"})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/organizer/center/snapshot/export":
			_ = json.NewEncoder(w).Encode(SnapshotExport{
				Files: []SnapshotExportFile{
					{FID: "f_a", CID: "999", RelPath: "未分类目录A/神秘视频.mp4", Name: "神秘视频.mp4", Size: 300 << 20},
					{FID: "f_b", CID: "999", RelPath: "合集B/2026-05-01测试.mp4", Name: "2026-05-01测试.mp4", Size: 300 << 20},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer arkSrv.Close()

	cfg := Config{ListenAddr: ":6657", ArkBaseURL: arkSrv.URL, NoAuth: true, DataDir: tmp}
	svc := NewService(cfg, st)
	srv := NewServer(cfg, svc, NewScheduler(svc, "Asia/Shanghai"))
	h := srv.Handler()

	// AC-21: Removed direct AI endpoints must return 404
	for _, ep := range []string{"/api/v1/ai/test", "/api/v1/plans/pln_1/items/ai-suggest"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, ep, bytes.NewBufferString(`{}`)))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("AC-21 expected 404 for %s, got %d", ep, rec.Code)
		}
	}

	// AC-22: Empty target_cid & target_key -> 400 VALIDATION_ERROR
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/ai/prompt-from-cid", bytes.NewBufferString(`{}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 VALIDATION_ERROR, got %d", rec.Code)
	}

	// AC-22: Cached snapshot hit (0 Ark requests)
	now := time.Now().Unix()
	_ = st.CreatePlan(context.Background(), PlanSummary{
		ID: "pln_cached", Name: "cached", TargetKey: "custom:ot_1", RootCID: "12345",
		Status: "ready", CreatedAt: now, UpdatedAt: now,
	}, &SnapshotExport{
		Files: []SnapshotExportFile{
			{FID: "fc_1", CID: "12345", RelPath: "老片目录/未知片段.mp4", Name: "未知片段.mp4", Size: 300 << 20},
		},
	}, nil)

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/ai/prompt-from-cid", bytes.NewBufferString(`{"target_cid":"12345","force_refresh":false,"user_note":"补全分类"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("cached prompt-from-cid failed: %d %s", rec.Code, rec.Body.String())
	}
	var cResp AICIDPromptResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &cResp)
	if cResp.Source != "cached_plan_snapshot" || cResp.SampledFiles != 1 || cResp.UnmatchedSampleCount != 1 || !strings.Contains(cResp.Prompt, "rule_changes") {
		t.Fatalf("AC-22 cached prompt-from-cid unexpected: %+v", cResp)
	}
	if scanCalled {
		t.Fatalf("AC-22 cached hit should not call Ark scan")
	}

	// AC-22: Uncached CID -> Ark temp target scan + defer delete cleanup
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/ai/prompt-from-cid", bytes.NewBufferString(`{"target_cid":"999","depth":4,"max_samples":120}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("ark_scan prompt-from-cid failed: %d %s", rec.Code, rec.Body.String())
	}
	var sResp AICIDPromptResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &sResp)
	if sResp.Source != "ark_scan" || !tempCreated || !tempDeleted || !scanCalled || sResp.SampledDirs != 2 || sResp.SampledFiles != 2 {
		t.Fatalf("AC-22 ark_scan prompt-from-cid unexpected: resp=%+v created=%v deleted=%v scan=%v", sResp, tempCreated, tempDeleted, scanCalled)
	}
}

func TestV14ProxySplitOutputRecentDaysPhase4AndSHA1IndexAC23ToAC25(t *testing.T) {
	tmp := t.TempDir()
	st, err := OpenStore(filepath.Join(tmp, "archiver.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()

	var (
		mu             sync.Mutex
		execRootCIDs   []string
		idxTempDeleted bool
	)
	arkSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/organizer/config":
			_ = json.NewEncoder(w).Encode(map[string]any{"auto_enabled": true, "retention_mode": "days", "retention_days": 7})
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/organizer/config":
			_ = json.NewEncoder(w).Encode(map[string]any{"saved": true, "retention_days": 7})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/organizer/preview":
			_ = json.NewEncoder(w).Encode(map[string]any{"move_count": 3, "empty_count": 1})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/organizer/run":
			_ = json.NewEncoder(w).Encode(map[string]any{"moved_count": 3, "deleted_empty": 1})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/settings/p115":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"enabled": true, "cloud_root_cid": "r0", "cloud_history_cid": "hist_cid",
				"governor": map[string]any{"circuit_open": false},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/organizer/targets":
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/organizer/targets":
			_ = json.NewEncoder(w).Encode(map[string]any{"item": map[string]any{"id": "ot_idx_1", "name": "tmp_idx", "kind": "cloud", "target": "out_cid", "depth": 10}})
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/organizer/targets/ot_idx_1":
			idxTempDeleted = true
			_ = json.NewEncoder(w).Encode(map[string]any{"deleted": true})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/organizer/center/state":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "done"})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/organizer/center/scan":
			_ = json.NewEncoder(w).Encode(map[string]any{"job_id": "scan_idx", "status": "running"})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/organizer/center/snapshot/export":
			_ = json.NewEncoder(w).Encode(SnapshotExport{
				Files: []SnapshotExportFile{
					{FID: "fo_1", CID: "out_cid", RelPath: "酒店偷拍/2026年/2026-11/2026-11-01已入库.mp4", Name: "2026-11-01已入库.mp4", Size: 300 << 20, SHA1: "sha_already_archived"},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/organizer/center/exec-csv":
			var req ArkExecCSVRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			execRootCIDs = append(execRootCIDs, req.RootCID)
			_ = json.NewEncoder(w).Encode(map[string]any{"job_id": "job_exec"})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/organizer/center/exec-csv/undo-log":
			_ = json.NewEncoder(w).Encode(ArkCSVUndoLog{
				JobID: "job_exec", RootCID: "out_cid",
				Entries: []ArkCSVUndoEntry{{ActionType: "file_move", FID: "f_new", OldParent: "shell_safe_cid", OldName: "2026-12-01新片.mp4", NewParent: "dst_cid", NewName: "2026-12-01新片.mp4", Moved: true}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer arkSrv.Close()

	cfg := Config{ListenAddr: ":6657", ArkBaseURL: arkSrv.URL, NoAuth: true, DataDir: tmp}
	svc := NewService(cfg, st)
	svc.trashMinInterval = 0
	svc.trash1500Sleep = 0
	svc.snapshotRefreshLag = 0
	mp := &mockP115{}
	svc.p115Factory = func(_ context.Context) (P115Operator, error) { return mp, nil }
	srv := NewServer(cfg, svc, NewScheduler(svc, "Asia/Shanghai"))
	h := srv.Handler()

	// AC-23: Proxy endpoints & sys:cloud:history in /targets
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/ark-date-archive/config", ""},
		{http.MethodPut, "/api/v1/ark-date-archive/config", `{"retention_mode":"days","retention_days":7}`},
		{http.MethodPost, "/api/v1/ark-date-archive/preview", ""},
		{http.MethodPost, "/api/v1/ark-date-archive/run", ""},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("AC-23 proxy %s %s failed: %d %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/targets", nil))
	if !strings.Contains(rec.Body.String(), "sys:cloud:history") {
		t.Fatalf("AC-23 expected sys:cloud:history in /targets: %s", rec.Body.String())
	}

	// AC-25: Sync output SHA1 index & verify stats
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/output-index/sync", bytes.NewBufferString(`{"output_root_cid":"out_cid"}`)))
	if rec.Code != http.StatusOK || !idxTempDeleted {
		t.Fatalf("AC-25 output-index/sync failed: %d %s deleted=%v", rec.Code, rec.Body.String(), idxTempDeleted)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/output-index/stats?output_root_cid=out_cid", nil))
	var stats OutputIndexStats
	_ = json.Unmarshal(rec.Body.Bytes(), &stats)
	if stats.IndexedCount != 1 {
		t.Fatalf("AC-25 expected indexed_count=1, got %+v", stats)
	}

	// AC-24 & AC-25: recent_days=7, cross-root output_root_cid, cross-root SHA1 dedup, Phase 4 safe shell cleanup
	nowTime := time.Date(2026, 12, 3, 12, 0, 0, 0, time.Local)
	snap := &SnapshotExport{
		Files: []SnapshotExportFile{
			// Too old (>7 days) -> filtered out by recent_days=7
			{FID: "f_old", CID: "shell_old_cid", RelPath: "2026-01-01/2026-01-01太旧.mp4", Name: "2026-01-01太旧.mp4", Size: 300 << 20, SHA1: "sha_old"},
			// Within 7 days, safe shell -> moved + shell cleaned in Phase 4
			{FID: "f_new", CID: "shell_safe_cid", RelPath: "2026-12-01/2026-12-01新片.mp4", Name: "2026-12-01新片.mp4", Size: 300 << 20, SHA1: "sha_new_moved"},
			// Within 7 days, hits output SHA1 index -> 待删除/重复文件/
			{FID: "f_dup_out", CID: "shell_safe_cid", RelPath: "2026-12-01/2026-12-01重复.mp4", Name: "2026-12-01重复.mp4", Size: 300 << 20, SHA1: "sha_already_archived"},
			// Within 7 days, unsafe shell (has locked child) -> shell MUST NOT get Phase 4 trash
			{FID: "f_lck", CID: "shell_locked_cid", RelPath: "2026-12-02/2026-12-02锁定.mp4", Name: "2026-12-02锁定.mp4", Size: 300 << 20, SHA1: "sha_lck"},
		},
	}
	outMap, _ := st.GetOutputSHA1Map(context.Background(), "out_cid")
	items := ComputePlanWithOptions("pln_v14", "hist_cid", snap, DefaultRuleConfig(), nil, ActiveLockInfo{
		LockedCIDs: map[string]bool{"f_lck": true},
	}, PlanComputeOptions{
		OutputRootCID: "out_cid",
		RecentDays:    7,
		OutputSHA1Map: outMap,
		Now:           nowTime,
	})

	var hasOld, hasDupOut, hasSafePhase4, hasLockedPhase4 bool
	for _, it := range items {
		if it.FID == "f_old" {
			hasOld = true
		}
		if it.FID == "f_dup_out" && it.ActionType == "delete" && strings.HasPrefix(it.GroupKey, "dup_output_") {
			hasDupOut = true
		}
		if it.ExecPhase == 4 && it.FID == "shell_safe_cid" {
			hasSafePhase4 = true
		}
		if it.ExecPhase == 4 && it.FID == "shell_locked_cid" {
			hasLockedPhase4 = true
		}
	}
	if hasOld || !hasDupOut || !hasSafePhase4 || hasLockedPhase4 {
		t.Fatalf("AC-24/25 ComputePlan mismatch: hasOld=%v hasDupOut=%v hasSafePhase4=%v hasLockedPhase4=%v",
			hasOld, hasDupOut, hasSafePhase4, hasLockedPhase4)
	}

	// Execute plan and verify cross-root exec-csv root_cid="out_cid", Phase 4 shell deletion, and incremental SHA1 index
	now := time.Now().Unix()
	_ = st.CreatePlan(context.Background(), PlanSummary{
		ID: "pln_v14", Name: "v14", TargetKey: "sys:cloud:history", RootCID: "hist_cid",
		OutputRootCID: "out_cid", RecentDays: 7, Status: "ready", CreatedAt: now, UpdatedAt: now,
	}, snap, items)

	// dry_run=true
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/plans/pln_v14/execute", bytes.NewBufferString(`{"dry_run":true}`)))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("v14 dry_run failed: %d %s", rec.Code, rec.Body.String())
	}
	time.Sleep(150 * time.Millisecond)

	// dry_run=false with confirm_trash=true
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/plans/pln_v14/execute", bytes.NewBufferString(`{"dry_run":false,"confirm_trash":true,"batch_interval_sec":1}`)))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("v14 exec failed: %d %s", rec.Code, rec.Body.String())
	}
	var execRunResp struct{ RunID string `json:"run_id"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &execRunResp)
	for i := 0; i < 40; i++ {
		rRec := httptest.NewRecorder()
		h.ServeHTTP(rRec, httptest.NewRequest(http.MethodGet, "/api/v1/runs/"+execRunResp.RunID, nil))
		var rs RunState
		_ = json.Unmarshal(rRec.Body.Bytes(), &rs)
		if rs.Status == "done" || rs.Status == "failed" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	mu.Lock()
	gotOutRoot := len(execRootCIDs) > 0 && execRootCIDs[0] == "out_cid"
	mu.Unlock()
	if !gotOutRoot {
		t.Fatalf("AC-24 expected exec-csv RootCID=out_cid, got %v", execRootCIDs)
	}

	mp.mu.Lock()
	deletedShell := len(mp.deletedFIDs) == 1 && mp.deletedFIDs[0] == "shell_safe_cid"
	mp.mu.Unlock()
	if !deletedShell {
		t.Fatalf("AC-24 expected Phase 4 deleted shell_safe_cid, got %v", mp.deletedFIDs)
	}

	// AC-25: incremental SHA1 index should now contain sha_new_moved (total 2)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/output-index/stats?output_root_cid=out_cid", nil))
	_ = json.Unmarshal(rec.Body.Bytes(), &stats)
	if stats.IndexedCount != 2 {
		t.Fatalf("AC-25 expected incremental indexed_count=2, got %+v", stats)
	}
}

func TestV15CustomTargetsManageAC26(t *testing.T) {
	tmp := t.TempDir()
	st, err := OpenStore(filepath.Join(tmp, "archiver.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()

	var deletedIDs []string
	arkSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/settings/p115":
			_ = json.NewEncoder(w).Encode(map[string]any{"enabled": true, "cloud_history_cid": "hist_1"})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/organizer/targets":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{
					{"id": "ot_123", "name": "老片合集", "kind": "cloud", "target": "31234567890", "depth": 10},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/organizer/targets":
			var req map[string]any
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"item": map[string]any{
					"id": "ot_new", "name": req["name"], "kind": "cloud", "target": req["target"], "depth": req["depth"],
				},
			})
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/organizer/targets/ot_123":
			deletedIDs = append(deletedIDs, "ot_123")
			_ = json.NewEncoder(w).Encode(map[string]any{"deleted": true})
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/organizer/targets/ot_missing":
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "TARGET_NOT_FOUND", "message": "target not found"}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer arkSrv.Close()

	cfg := Config{ListenAddr: ":6657", ArkBaseURL: arkSrv.URL, NoAuth: true, DataDir: tmp}
	svc := NewService(cfg, st)
	srv := NewServer(cfg, svc, NewScheduler(svc, "Asia/Shanghai"))
	h := srv.Handler()

	// 1. GET /api/v1/targets -> deletable=false for system, deletable=true + id for custom
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/targets", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /targets failed: %d", rec.Code)
	}
	var listResp struct{ Items []TargetOption `json:"items"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &listResp)
	if len(listResp.Items) != 2 || listResp.Items[0].Deletable || !listResp.Items[1].Deletable || listResp.Items[1].ID != "ot_123" {
		t.Fatalf("AC-26 unexpected GET /targets items: %+v", listResp.Items)
	}

	// 2. POST /api/v1/targets validation & 201 Created
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/targets", bytes.NewBufferString(`{"name":"../bad","cid":"123"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid name, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/targets", bytes.NewBufferString(`{"name":"新常用目录","cid":"987654"}`)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d %s", rec.Code, rec.Body.String())
	}
	var createResp struct{ Item TargetOption `json:"item"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &createResp)
	if createResp.Item.ID != "ot_new" || createResp.Item.Depth != 10 || !createResp.Item.Deletable {
		t.Fatalf("AC-26 unexpected created item: %+v", createResp.Item)
	}

	// 3. DELETE /api/v1/targets/{id}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/targets/sys:cloud:history", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when deleting sys: target, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/targets/custom:ot_123", nil))
	if rec.Code != http.StatusOK || len(deletedIDs) != 1 || deletedIDs[0] != "ot_123" {
		t.Fatalf("AC-26 delete custom:ot_123 failed: code=%d deleted=%v", rec.Code, deletedIDs)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/targets/ot_missing", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 NOT_FOUND for missing target, got %d", rec.Code)
	}
}

func TestV16ArkSourcesAC27(t *testing.T) {
	tmp := t.TempDir()
	st, err := OpenStore(filepath.Join(tmp, "archiver.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer func() { _ = st.Close() }()

	arkSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/sources":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{
					{"id": "src_1", "name": "外部电影盘", "kind": "cloud", "enabled": true, "config_json": `{"cid":"31234567890"}`},
					{"id": "src_2", "name": "NAS本地挂载", "kind": "local", "enabled": false, "config_json": `{"path":"/data/extra"}`},
				},
			})
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/organizer/config":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			_ = json.NewEncoder(w).Encode(body)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))

	cfg := Config{ListenAddr: ":6657", ArkBaseURL: arkSrv.URL, NoAuth: true, DataDir: tmp}
	svc := NewService(cfg, st)
	srv := NewServer(cfg, svc, NewScheduler(svc, "Asia/Shanghai"))
	h := srv.Handler()

	// 1. GET /api/v1/ark-sources parses config_json cleanly
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/ark-sources", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/ark-sources failed: %d %s", rec.Code, rec.Body.String())
	}
	var resp struct{ Items []ArkSourceOption `json:"items"` }
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if len(resp.Items) != 2 ||
		resp.Items[0].Type != "cloud" || resp.Items[0].Detail != "31234567890" || !resp.Items[0].Enabled ||
		resp.Items[1].Type != "local" || resp.Items[1].Detail != "/data/extra" || resp.Items[1].Enabled {
		t.Fatalf("AC-27 unexpected ark-sources items: %+v", resp.Items)
	}

	// 2. PUT /api/v1/ark-date-archive/config passes retention_mode & extra_source_ids
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/ark-date-archive/config", bytes.NewBufferString(`{"retention_mode":"current_month","extra_source_ids":["src_1","src_2"]}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"retention_mode":"current_month"`) || !strings.Contains(rec.Body.String(), `"src_2"`) {
		t.Fatalf("AC-27 ark-date-archive pass-through failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Ark unreachable -> 502 ARK_UNREACHABLE
	arkSrv.Close()
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/ark-sources", nil))
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "ARK_UNREACHABLE") {
		t.Fatalf("AC-27 expected 502 ARK_UNREACHABLE, got %d %s", rec.Code, rec.Body.String())
	}
}
