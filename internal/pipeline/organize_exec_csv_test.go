package pipeline

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/zaiwuli/Ark/internal/p115"
	"github.com/zaiwuli/Ark/internal/store"
)

func waitCenterDone(t *testing.T, svc *Service) CenterJobState {
	t.Helper()
	for range 200 {
		st := svc.CenterJobState()
		if st.Status != "running" {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("center job timed out: %+v", svc.CenterJobState())
	return CenterJobState{}
}

func TestCenterExecCSVDryRunExecQuarantineAndRollback(t *testing.T) {
	prevDelay := csvExecBatchDelay
	csvExecBatchDelay = 0
	t.Cleanup(func() { csvExecBatchDelay = prevDelay })

	tmp := t.TempDir()
	st, err := store.Open(filepath.Join(tmp, "ark.db"), filepath.Join(tmp, "secret.key"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	mock := p115.NewMockClient()
	mock.Listings["root_1"] = []p115.CloudFile{
		{FID: "d_src", CID: "root_1", Name: "inbox", IsDir: true},
		{FID: "d_pack", CID: "root_1", Name: "OldPack", IsDir: true},
	}
	mock.Listings["d_src"] = []p115.CloudFile{
		{FID: "f1", CID: "d_src", Name: "raw1.mkv", Size: 1000},
		{FID: "f2", CID: "d_src", Name: "raw2.mkv", Size: 2000},
		{FID: "f_junk", CID: "d_src", Name: "ad.txt", Size: 50},
		{FID: "f_del", CID: "d_src", Name: "dup.mkv", Size: 2000},
	}

	svc := NewServiceWithOptions(st, ServiceOptions{Timezone: "Asia/Shanghai", DataDir: tmp, WorkDir: tmp})
	svc.SetPort(mock, P115Settings{Enabled: true, Cookie: "UID=1", CloudRootCID: "c_root"})

	// Populate snapshot so f1's parent CID & name are known with 0 extra API calls.
	ct, err := svc.UpsertOrganizeTarget(t.Context(), OrganizeTarget{Name: "测试根", Kind: "cloud", Target: "root_1", Depth: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartCenterScan(CenterScanRequest{TargetKeys: []string{"custom:" + ct.ID}}); err != nil {
		t.Fatal(err)
	}
	waitCenterDone(t, svc)

	items := []CenterExecCSVItem{
		// 1. file_move by FID + rename
		{ActionType: "file_move", FID: "f1", SrcPath: "inbox/raw1.mkv", DstPath: "影视/2026/Movie1.mkv"},
		// 2. file_move by src_path only (same destination dir -> shares folder cache & batch)
		{ActionType: "file_move", SrcPath: "inbox/raw2.mkv", DstPath: "影视/2026/raw2.mkv"},
		// 3. folder_move + rename
		{ActionType: "folder_move", SrcPath: "OldPack", DstPath: "归档/NewPack"},
		// 4. cleanup -> must move to root_1/待清理/, NEVER delete
		{ActionType: "cleanup", FID: "f_junk", SrcPath: "inbox/ad.txt", DstPath: ""},
		// 5. delete -> must move to root_1/待删除/, NEVER delete
		{ActionType: "待删除", FID: "f_del", SrcPath: "inbox/dup.mkv", DstPath: "dup.mkv"},
		// 6. traversal path rejected
		{ActionType: "file_move", FID: "f_bad", SrcPath: "inbox/x.mkv", DstPath: "../escape.mkv"},
	}

	// Dry run must perform ZERO mutations.
	if _, err := svc.StartCenterExecCSV(CenterExecCSVRequest{RootCID: "root_1", DryRun: true, Items: items}); err != nil {
		t.Fatalf("dry run start: %v", err)
	}
	dryState := waitCenterDone(t, svc)
	if dryState.Status != "done" || dryState.Result == nil || dryState.Result.FailedCount != 1 {
		t.Fatalf("unexpected dry run state: %+v", dryState)
	}
	if len(mock.Moved) != 0 || len(mock.Renamed) != 0 || len(mock.Deleted) != 0 || len(mock.Folders) != 0 {
		t.Fatalf("dry run must not mutate 115: moved=%v renamed=%v deleted=%v folders=%v", mock.Moved, mock.Renamed, mock.Deleted, mock.Folders)
	}
	if _, err := svc.LastCSVUndoLog(t.Context()); err != ErrNoCSVUndoLog {
		t.Fatalf("dry run must not save undo log, got %v", err)
	}

	// Real execution.
	if _, err := svc.StartCenterExecCSV(CenterExecCSVRequest{RootCID: "root_1", DryRun: false, Items: items}); err != nil {
		t.Fatalf("exec start: %v", err)
	}
	execState := waitCenterDone(t, svc)
	if execState.Status != "done" || execState.Result == nil {
		t.Fatalf("unexpected exec state: %+v", execState)
	}
	if execState.Result.MovedCount != 5 || execState.Result.RenamedCount != 2 || execState.Result.FailedCount != 1 {
		t.Fatalf("expected moved=5 renamed=2 failed=1, got %+v", execState.Result)
	}
	if len(mock.Deleted) != 0 {
		t.Fatalf("exec-csv must NEVER permanently delete: deleted=%v", mock.Deleted)
	}
	if _, ok := mock.Folders["root_1/待清理"]; !ok {
		t.Fatalf("expected quarantine folder root_1/待清理, got folders=%v", mock.Folders)
	}
	if _, ok := mock.Folders["root_1/待删除"]; !ok {
		t.Fatalf("expected quarantine folder root_1/待删除, got folders=%v", mock.Folders)
	}

	// Verify undo log persisted & accurate.
	undoLog, err := svc.LastCSVUndoLog(t.Context())
	if err != nil {
		t.Fatalf("LastCSVUndoLog: %v", err)
	}
	if len(undoLog.Entries) != 5 {
		t.Fatalf("expected 5 undo entries, got %+v", undoLog.Entries)
	}
	byFID := make(map[string]CSVUndoEntry, len(undoLog.Entries))
	for _, e := range undoLog.Entries {
		byFID[e.FID] = e
	}
	if e := byFID["f1"]; e.OldParent != "d_src" || e.OldName != "raw1.mkv" || e.NewName != "Movie1.mkv" || !e.Moved || !e.Renamed {
		t.Fatalf("unexpected undo entry for f1: %+v", e)
	}
	if e := byFID["d_pack"]; e.OldParent != "root_1" || e.OldName != "OldPack" || e.NewName != "NewPack" || !e.Moved || !e.Renamed {
		t.Fatalf("unexpected undo entry for d_pack: %+v", e)
	}

	// Rollback must restore names and move items back to original parents.
	mock.Moved = nil
	mock.Renamed = nil
	if _, err := svc.StartCenterRollbackCSV(t.Context()); err != nil {
		t.Fatalf("StartCenterRollbackCSV: %v", err)
	}
	rbState := waitCenterDone(t, svc)
	if rbState.Status != "done" || rbState.Result == nil {
		t.Fatalf("unexpected rollback state: %+v", rbState)
	}
	if rbState.Result.MovedCount != 5 || rbState.Result.RenamedCount != 2 || rbState.Result.FailedCount != 0 {
		t.Fatalf("expected rollback moved=5 renamed=2 failed=0, got %+v", rbState.Result)
	}

	// Verify fatal error recognition for Governor error codes.
	for _, code := range []string{"REQUEST_BUDGET_EXCEEDED", "REMOTE_CIRCUIT_OPEN", "REMOTE_RATE_LIMIT", "AUTH_OR_CHALLENGE_REQUIRED"} {
		if !isCloudScanFatalErr(&p115.AdapterError{Code: code}) {
			t.Fatalf("expected %s to be treated as fatal", code)
		}
	}
}
