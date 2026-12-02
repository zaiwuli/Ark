package pipeline

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zaiwuli/Ark/internal/store"
)

func TestOrganizeDepthCapAndOneShotOverride(t *testing.T) {
	tmp := t.TempDir()
	st, err := store.Open(filepath.Join(tmp, "ark.db"), filepath.Join(tmp, "secret.key"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := NewServiceWithOptions(st, ServiceOptions{Timezone: "Asia/Shanghai", DataDir: tmp, WorkDir: tmp})

	// Saved target depth: 10 kept, 99 clamped to MaxOrganizeDepth.
	root := filepath.Join(tmp, "deep")
	saved, err := svc.UpsertOrganizeTarget(t.Context(), OrganizeTarget{Name: "deep", Kind: "local", Target: root, Depth: 99})
	if err != nil || saved.Depth != MaxOrganizeDepth {
		t.Fatalf("expected depth clamped to %d, got %+v err=%v", MaxOrganizeDepth, saved, err)
	}
	saved.Depth = 1
	if saved, err = svc.UpsertOrganizeTarget(t.Context(), saved); err != nil || saved.Depth != 1 {
		t.Fatalf("expected depth 1 saved, got %+v err=%v", saved, err)
	}

	// Build a 9-level-deep local tree: deep/l1/l2/.../l8/leaf.mkv
	dir := root
	for i := 1; i <= 8; i++ {
		dir = filepath.Join(dir, fmt.Sprintf("l%d", i))
	}
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "leaf.mkv"), []byte("x"), 0o644)

	scan := func(req CenterScanRequest) int {
		t.Helper()
		if _, err := svc.StartCenterScan(req); err != nil {
			t.Fatal(err)
		}
		for range 200 {
			if svc.CenterJobState().Status != "running" {
				break
			}
			time.Sleep(15 * time.Millisecond)
		}
		exp, err := svc.ExportCenterSnapshot("", "")
		if err != nil {
			t.Fatal(err)
		}
		return exp.FileCount
	}

	keys := []string{"custom:" + saved.ID}
	if n := scan(CenterScanRequest{TargetKeys: keys}); n != 0 {
		t.Fatalf("saved depth 1 must not reach the deep leaf, got %d files", n)
	}
	// One-shot override must bypass the cached shallow snapshot and reach level 9.
	if n := scan(CenterScanRequest{TargetKeys: keys, Depth: 10}); n != 1 {
		t.Fatalf("depth override 10 should find the deep leaf, got %d files", n)
	}
	// Override is not persisted.
	list, _ := svc.ListOrganizeTargets(t.Context())
	if len(list) != 1 || list[0].Depth != 1 {
		t.Fatalf("depth override must not be persisted, got %+v", list)
	}
}
