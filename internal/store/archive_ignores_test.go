package store

import "testing"

func TestDeletedArchivePipelineIsNotReadopted(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()

	// Cloud: delete one pipeline -> same identity must not come back on next scan.
	id, created, err := s.CreateCloudArchivePipeline(ctx, "", "src", "cloud:f1:100", "a.rar", "2026-12-02", 100, "{}", "{}")
	if err != nil || !created {
		t.Fatalf("first create: created=%v err=%v", created, err)
	}
	if err := s.DeletePipeline(ctx, id, true); err != nil {
		t.Fatal(err)
	}
	if _, created, err = s.CreateCloudArchivePipeline(ctx, "", "src", "cloud:f1:100", "a.rar", "2026-12-02", 100, "{}", "{}"); err != nil || created {
		t.Fatalf("deleted cloud archive must not be re-adopted: created=%v err=%v", created, err)
	}

	// Local: bulk clear -> same identity must not come back.
	in := LocalArchiveInput{Identity: "local:/w/b.zip:10:1", SourceID: "src", Name: "b.zip", TargetDate: "2026-12-02", Size: 10, LocatorJSON: "{}", PolicyJSON: "{}"}
	if created, err := s.CreateLocalArchivePipeline(ctx, in); err != nil || !created {
		t.Fatalf("local create: created=%v err=%v", created, err)
	}
	if n, err := s.ClearPipelines(ctx, "all"); err != nil || n != 1 {
		t.Fatalf("clear all: n=%d err=%v", n, err)
	}
	if created, err := s.CreateLocalArchivePipeline(ctx, in); err != nil || created {
		t.Fatalf("cleared local archive must not be re-adopted: created=%v err=%v", created, err)
	}

	// A different archive is still adopted normally.
	if _, created, err := s.CreateCloudArchivePipeline(ctx, "", "src", "cloud:f2:200", "c.rar", "2026-12-02", 200, "{}", "{}"); err != nil || !created {
		t.Fatalf("new archive should be adopted: created=%v err=%v", created, err)
	}
}
