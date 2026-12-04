package archiver

import (
	"bytes"
	"crypto/subtle"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	webarchiver "github.com/zaiwuli/Ark/web_archiver"
)

const inPlaceOutputSentinel = "__IN_PLACE__"

type Server struct {
	cfg   Config
	svc   *Service
	sched *Scheduler
	mux   *http.ServeMux
}

func NewServer(cfg Config, svc *Service, sched *Scheduler) *Server {
	s := &Server{
		cfg:   cfg,
		svc:   svc,
		sched: sched,
		mux:   http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.securityMiddleware(s.mux)
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})
	s.mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		dbReady := s.svc.store.Ping(r.Context()) == nil
		code := http.StatusOK
		status := "ready"
		if !dbReady {
			code = http.StatusServiceUnavailable
			status = "not_ready"
		}
		writeJSON(w, code, map[string]any{"status": status, "db_ready": dbReady})
	})

	s.mux.HandleFunc("GET /api/v1/status", s.handleStatus)
	s.mux.HandleFunc("GET /api/v1/targets", s.withAuth(s.handleTargets))
	s.mux.HandleFunc("POST /api/v1/targets", s.withAuth(s.handleCreateTarget))
	s.mux.HandleFunc("DELETE /api/v1/targets/{id}", s.withAuth(s.handleDeleteTarget))
	s.mux.HandleFunc("POST /api/v1/plans/scan", s.withAuth(s.handleScan))
	s.mux.HandleFunc("GET /api/v1/plans", s.withAuth(s.handleListPlans))
	s.mux.HandleFunc("GET /api/v1/plans/{id}", s.withAuth(s.handleGetPlan))
	s.mux.HandleFunc("POST /api/v1/plans/{id}/recompute", s.withAuth(s.handleRecompute))
	s.mux.HandleFunc("DELETE /api/v1/plans/{id}", s.withAuth(s.handleDeletePlan))
	s.mux.HandleFunc("GET /api/v1/plans/{id}/items", s.withAuth(s.handleListPlanItems))
	s.mux.HandleFunc("PATCH /api/v1/plans/{id}/items/{item_id}", s.withAuth(s.handleDecideItem))
	s.mux.HandleFunc("POST /api/v1/plans/{id}/items/batch", s.withAuth(s.handleBatchDecide))
	s.mux.HandleFunc("POST /api/v1/plans/{id}/preview-name", s.withAuth(s.handlePreviewName))
	s.mux.HandleFunc("POST /api/v1/plans/{id}/execute", s.withAuth(s.handleExecute))

	s.mux.HandleFunc("GET /api/v1/runs", s.withAuth(s.handleListRuns))
	s.mux.HandleFunc("GET /api/v1/runs/{run_id}", s.withAuth(s.handleGetRun))
	s.mux.HandleFunc("POST /api/v1/runs/{run_id}/cancel", s.withAuth(s.handleCancelRun))
	s.mux.HandleFunc("POST /api/v1/runs/{run_id}/rollback", s.withAuth(s.handleRollbackRun))
	s.mux.HandleFunc("GET /api/v1/runs/{run_id}/trash-audit", s.withAuth(s.handleTrashAudit))

	s.mux.HandleFunc("GET /api/v1/rules", s.withAuth(s.handleGetRules))
	s.mux.HandleFunc("PUT /api/v1/rules", s.withAuth(s.handlePutRules))
	s.mux.HandleFunc("POST /api/v1/rules/reset-categories", s.withAuth(s.handleResetCategories))

	s.mux.HandleFunc("POST /api/v1/ai/prompt-from-cid", s.withAuth(s.handlePromptFromCID))
	s.mux.HandleFunc("POST /api/v1/plans/{id}/ai-prompt", s.withAuth(s.handleAIPrompt))
	s.mux.HandleFunc("POST /api/v1/plans/{id}/ai-import", s.withAuth(s.handleAIImport))

	s.mux.HandleFunc("GET /api/v1/ark-date-archive/config", s.withAuth(s.handleGetArkDateConfig))
	s.mux.HandleFunc("PUT /api/v1/ark-date-archive/config", s.withAuth(s.handlePutArkDateConfig))
	s.mux.HandleFunc("POST /api/v1/ark-date-archive/preview", s.withAuth(s.handlePreviewArkDate))
	s.mux.HandleFunc("POST /api/v1/ark-date-archive/run", s.withAuth(s.handleRunArkDate))
	s.mux.HandleFunc("GET /api/v1/ark-sources", s.withAuth(s.handleArkSources))

	s.mux.HandleFunc("GET /api/v1/output-index/stats", s.withAuth(s.handleOutputIndexStats))
	s.mux.HandleFunc("POST /api/v1/output-index/sync", s.withAuth(s.handleOutputIndexSync))

	s.mux.HandleFunc("GET /api/v1/schedules", s.withAuth(s.handleListSchedules))
	s.mux.HandleFunc("POST /api/v1/schedules", s.withAuth(s.handleCreateSchedule))
	s.mux.HandleFunc("PUT /api/v1/schedules/{id}", s.withAuth(s.handleUpdateSchedule))
	s.mux.HandleFunc("DELETE /api/v1/schedules/{id}", s.withAuth(s.handleDeleteSchedule))
	s.mux.HandleFunc("POST /api/v1/schedules/{id}/trigger", s.withAuth(s.handleTriggerSchedule))

	distFS := webarchiver.DistFS()
	fileServer := http.FileServer(http.FS(distFS))
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/health/") {
			writeErr(w, http.StatusNotFound, "NOT_FOUND", "endpoint not found")
			return
		}
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p != "" && p != "index.html" {
			if f, err := distFS.Open(p); err == nil {
				_ = f.Close()
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		indexBytes, err := fs.ReadFile(distFS, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if !bytes.Contains(indexBytes, []byte("mp_redesign.css")) {
			indexBytes = bytes.Replace(indexBytes, []byte("</head>"), []byte("  <link rel=\"stylesheet\" href=\"mp_redesign.css\" />\n</head>"), 1)
		}
		if !bytes.Contains(indexBytes, []byte("live_ux.js")) {
			indexBytes = bytes.Replace(indexBytes, []byte("</body>"), []byte("  <script src=\"live_ux.js\"></script>\n  <script src=\"mp_redesign.js\"></script>\n</body>"), 1)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(indexBytes)
	})
}

func (s *Server) securityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")

		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete {
			hasBearer := strings.HasPrefix(strings.TrimSpace(r.Header.Get("Authorization")), "Bearer ")
			if !hasBearer {
				if origin := r.Header.Get("Origin"); origin != "" && !sameHostOrigin(origin, r.Host) {
					writeErr(w, http.StatusForbidden, "CROSS_ORIGIN_FORBIDDEN", "cross-origin mutation rejected")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.cfg.NoAuth && s.cfg.AccessToken != "" {
			authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
			if !strings.HasPrefix(authHeader, "Bearer ") {
				writeErr(w, http.StatusUnauthorized, "LOGIN_REQUIRED", "Bearer token required")
				return
			}
			got := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
			if subtle.ConstantTimeCompare([]byte(got), []byte(s.cfg.AccessToken)) != 1 {
				writeErr(w, http.StatusUnauthorized, "INVALID_TOKEN", "invalid access token")
				return
			}
		}
		next(w, r)
	}
}

func (s *Server) isAuthenticated(r *http.Request) bool {
	if s.cfg.NoAuth || s.cfg.AccessToken == "" {
		return true
	}
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(authHeader, "Bearer ") {
		return false
	}
	got := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.cfg.AccessToken)) == 1
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.svc.GetStatus(r.Context(), s.isAuthenticated(r)))
}

func (s *Server) handleTargets(w http.ResponseWriter, r *http.Request) {
	items, err := s.svc.ListTargets(r.Context())
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateTarget(w http.ResponseWriter, r *http.Request) {
	var req CreateTargetRequest
	if err := decodeJSON(r, &req, 16*1024); err != nil {
		writeErr(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body")
		return
	}
	item, err := s.svc.CreateCustomTarget(r.Context(), req)
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"item": item})
}

func (s *Server) handleDeleteTarget(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.DeleteCustomTarget(r.Context(), r.PathValue("id")); err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	var req ScanRequest
	if err := decodeJSON(r, &req, 64*1024); err != nil {
		writeErr(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.OutputRootCID) == inPlaceOutputSentinel {
		resolved := strings.TrimSpace(req.TargetCID)
		if resolved == "" && strings.TrimSpace(req.TargetKey) != "" {
			if targets, err := s.svc.ListTargets(r.Context()); err == nil {
				for _, t := range targets {
					if t.TargetKey == req.TargetKey && strings.TrimSpace(t.CID) != "" {
						resolved = strings.TrimSpace(t.CID)
						break
					}
				}
			}
		}
		req.OutputRootCID = resolved
	}
	plan, run, err := s.svc.StartScan(r.Context(), req)
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"plan_id": plan.ID,
		"run_id":  run.RunID,
		"status":  run.Status,
	})
}

func (s *Server) handleListPlans(w http.ResponseWriter, r *http.Request) {
	page, pageSize := parsePaging(r, 20)
	items, total, err := s.svc.store.ListPlans(r.Context(), page, pageSize)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": total, "page": page, "page_size": pageSize,
	})
}

func (s *Server) handleGetPlan(w http.ResponseWriter, r *http.Request) {
	plan, err := s.svc.store.GetPlan(r.Context(), r.PathValue("id"))
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (s *Server) handleRecompute(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ResetManual bool `json:"reset_manual"`
	}
	_ = decodeJSON(r, &req, 4096)
	plan, err := s.svc.RecomputePlan(r.Context(), r.PathValue("id"), req.ResetManual)
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (s *Server) handleDeletePlan(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.store.DeletePlan(r.Context(), r.PathValue("id")); err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleListPlanItems(w http.ResponseWriter, r *http.Request) {
	planID := r.PathValue("id")
	if _, err := s.svc.store.GetPlan(r.Context(), planID); err != nil {
		handleServiceErr(w, err)
		return
	}
	q := r.URL.Query()
	page, pageSize := parsePaging(r, 50)
	var arkLocked *bool
	if v := strings.TrimSpace(q.Get("ark_locked")); v != "" {
		b := v == "true" || v == "1"
		arkLocked = &b
	}
	items, total, err := s.svc.store.ListPlanItems(r.Context(), planID, ItemQuery{
		ReviewOnly:     q.Get("review_only") == "true" || q.Get("review_only") == "1",
		ReviewReason:   strings.TrimSpace(q.Get("review_reason")),
		Category:       strings.TrimSpace(q.Get("category")),
		ActionType:     strings.TrimSpace(q.Get("action_type")),
		DecisionStatus: strings.TrimSpace(q.Get("decision_status")),
		ArkLocked:      arkLocked,
		Query:          strings.TrimSpace(q.Get("q")),
		Page:           page,
		PageSize:       pageSize,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": total, "page": page, "page_size": pageSize,
	})
}

func (s *Server) handleDecideItem(w http.ResponseWriter, r *http.Request) {
	var req ItemDecisionRequest
	if err := decodeJSON(r, &req, 32*1024); err != nil {
		writeErr(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body")
		return
	}
	item, plan, err := s.svc.DecideItem(r.Context(), r.PathValue("id"), r.PathValue("item_id"), req)
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"item": item, "plan": plan})
}

func (s *Server) handleBatchDecide(w http.ResponseWriter, r *http.Request) {
	var req BatchDecisionRequest
	if err := decodeJSON(r, &req, 512*1024); err != nil {
		writeErr(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body")
		return
	}
	if len(req.ItemIDs) == 0 || len(req.ItemIDs) > 1000 {
		writeErr(w, http.StatusBadRequest, "VALIDATION_ERROR", "item_ids must contain 1..1000 items")
		return
	}
	updated, plan, err := s.svc.BatchDecide(r.Context(), r.PathValue("id"), req)
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": updated, "plan": plan})
}

func (s *Server) handlePreviewName(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RawName   string `json:"raw_name"`
		YearMonth string `json:"year_month"`
	}
	if err := decodeJSON(r, &req, 16*1024); err != nil {
		writeErr(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body")
		return
	}
	cleaned, err := s.svc.PreviewName(r.Context(), r.PathValue("id"), req.RawName, req.YearMonth)
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cleaned_name": cleaned})
}

func (s *Server) handleExecute(w http.ResponseWriter, r *http.Request) {
	var req ExecuteRequest
	if err := decodeJSON(r, &req, 256*1024); err != nil {
		writeErr(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body")
		return
	}
	run, err := s.svc.StartExecute(r.Context(), r.PathValue("id"), req)
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"run_id":  run.RunID,
		"status":  run.Status,
		"dry_run": req.DryRun,
	})
}

func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	page, pageSize := parsePaging(r, 20)
	items, total, err := s.svc.store.ListRuns(r.Context(), strings.TrimSpace(r.URL.Query().Get("plan_id")), page, pageSize)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": total, "page": page, "page_size": pageSize,
	})
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.svc.store.GetRun(r.Context(), r.PathValue("run_id"))
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) handleCancelRun(w http.ResponseWriter, r *http.Request) {
	ok := s.svc.CancelRun(r.PathValue("run_id"))
	writeJSON(w, http.StatusOK, map[string]any{"cancelled": ok})
}

func (s *Server) handleRollbackRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.svc.StartRollback(r.Context(), r.PathValue("run_id"))
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"run_id": run.RunID,
		"status": run.Status,
	})
}

func (s *Server) handleTrashAudit(w http.ResponseWriter, r *http.Request) {
	runID := r.PathValue("run_id")
	if _, err := s.svc.store.GetRun(r.Context(), runID); err != nil {
		handleServiceErr(w, err)
		return
	}
	items, err := s.svc.store.ListTrashAudit(r.Context(), runID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	if strings.EqualFold(r.URL.Query().Get("format"), "csv") {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", "trash-audit-"+runID+".csv"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"id", "run_id", "fid", "src_cid", "name", "src_path", "sha1", "size_bytes", "reason", "sha1_synced", "deleted_at"})
		for _, it := range items {
			_ = cw.Write([]string{
				it.ID, it.RunID, it.FID, it.SrcCID, it.Name, it.SrcPath, it.SHA1,
				strconv.FormatInt(it.SizeBytes, 10), it.Reason,
				strconv.FormatBool(it.SHA1Synced), strconv.FormatInt(it.DeletedAt, 10),
			})
		}
		cw.Flush()
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleGetRules(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.svc.store.GetRules(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handlePutRules(w http.ResponseWriter, r *http.Request) {
	var cfg RuleConfig
	if err := decodeJSON(r, &cfg, 256*1024); err != nil {
		writeErr(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body")
		return
	}
	for _, c := range cfg.Categories {
		if strings.Contains(c.Name, "..") || strings.Contains(c.TargetPath, "..") {
			writeErr(w, http.StatusBadRequest, "VALIDATION_ERROR", "category name/target_path cannot contain ..")
			return
		}
	}
	if cfg.CleanOptions.RegexRules != nil {
		for _, rx := range *cfg.CleanOptions.RegexRules {
			pat := strings.TrimSpace(rx.Pattern)
			if pat == "" {
				continue
			}
			if _, err := regexp.Compile(pat); err != nil {
				writeErr(w, http.StatusBadRequest, "VALIDATION_ERROR", fmt.Sprintf("invalid regex rule %q: %v", rx.Name, err))
				return
			}
		}
	}
	for _, rawRx := range cfg.CleanOptions.CustomStripRegexes {
		pat := strings.TrimSpace(rawRx)
		if pat == "" {
			continue
		}
		if _, err := regexp.Compile(pat); err != nil {
			writeErr(w, http.StatusBadRequest, "VALIDATION_ERROR", fmt.Sprintf("invalid custom regex %q: %v", pat, err))
			return
		}
	}
	saved, err := s.svc.store.SaveRules(r.Context(), cfg)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleResetCategories(w http.ResponseWriter, r *http.Request) {
	saved, err := s.svc.store.ResetCategories(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handlePromptFromCID(w http.ResponseWriter, r *http.Request) {
	var req AICIDPromptRequest
	if err := decodeJSON(r, &req, 32*1024); err != nil {
		writeErr(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body")
		return
	}
	resp, err := s.svc.PromptFromCID(r.Context(), req)
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAIPrompt(w http.ResponseWriter, r *http.Request) {
	var req AIPromptExportRequest
	_ = decodeJSON(r, &req, 64*1024)
	resp, err := s.svc.ExportAIPrompt(r.Context(), r.PathValue("id"), req)
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAIImport(w http.ResponseWriter, r *http.Request) {
	var req AIImportRequest
	if err := decodeJSON(r, &req, 1024*1024); err != nil {
		writeErr(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.RawText) == "" {
		writeErr(w, http.StatusBadRequest, "INVALID_AI_JSON", "raw_text is required")
		return
	}
	resp, err := s.svc.ImportAIJSON(r.Context(), r.PathValue("id"), req)
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleListSchedules(w http.ResponseWriter, r *http.Request) {
	items, err := s.svc.store.ListSchedules(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleCreateSchedule(w http.ResponseWriter, r *http.Request) {
	var sc ScheduleConfig
	if err := decodeJSON(r, &sc, 32*1024); err != nil {
		writeErr(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body")
		return
	}
	if strings.TrimSpace(sc.TargetCID) == "" && strings.TrimSpace(sc.TargetKey) == "" {
		writeErr(w, http.StatusBadRequest, "VALIDATION_ERROR", "target_cid or target_key required")
		return
	}
	sc.ID = NewID("sch")
	applyScheduleDefaults(&sc)
	if sc.Enabled {
		if next, ok := NextCronTime(sc.CronExpr, time.Now()); ok {
			sc.NextRunAt = next.Unix()
		}
	}
	if err := s.svc.store.UpsertSchedule(r.Context(), sc); err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"item": sc})
}

func (s *Server) handleUpdateSchedule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, err := s.svc.store.GetSchedule(r.Context(), id)
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	var sc ScheduleConfig
	if err := decodeJSON(r, &sc, 32*1024); err != nil {
		writeErr(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body")
		return
	}
	sc.ID = id
	sc.LastRunAt = existing.LastRunAt
	sc.LastStatus = existing.LastStatus
	sc.LastPlanID = existing.LastPlanID
	sc.LastSummary = existing.LastSummary
	applyScheduleDefaults(&sc)
	if sc.Enabled {
		if next, ok := NextCronTime(sc.CronExpr, time.Now()); ok {
			sc.NextRunAt = next.Unix()
		}
	} else {
		sc.NextRunAt = 0
	}
	if err := s.svc.store.UpsertSchedule(r.Context(), sc); err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"item": sc})
}

func (s *Server) handleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	if err := s.svc.store.DeleteSchedule(r.Context(), r.PathValue("id")); err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *Server) handleTriggerSchedule(w http.ResponseWriter, r *http.Request) {
	plan, run, err := s.sched.ExecuteSchedule(r.Context(), r.PathValue("id"))
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"plan_id": plan.ID,
		"run_id":  run.RunID,
	})
}

func applyScheduleDefaults(sc *ScheduleConfig) {
	if strings.TrimSpace(sc.Name) == "" {
		sc.Name = "定时归档任务"
	}
	if strings.TrimSpace(sc.CronExpr) == "" {
		sc.CronExpr = "30 3 * * *"
	}
	if sc.Depth <= 0 || sc.Depth > 10 {
		sc.Depth = 10
	}
	if sc.Policy == "" {
		sc.Policy = "auto_safe_only"
	}
	if sc.MaxAutoItems <= 0 {
		sc.MaxAutoItems = 2000
	}
}

func handleServiceErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		writeErr(w, http.StatusNotFound, "NOT_FOUND", "resource not found")
	case errors.Is(err, ErrValidation):
		writeErr(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, ErrJobBusy):
		writeErr(w, http.StatusConflict, "JOB_BUSY", "another archiver job is running")
	case errors.Is(err, ErrArkOrganizeBusy):
		writeErr(w, http.StatusConflict, "ARK_ORGANIZE_BUSY", "Ark organize center is busy")
	case errors.Is(err, ErrArkCircuitOpen):
		writeErr(w, http.StatusConflict, "ARK_P115_CIRCUIT_OPEN", "Ark 115 client disabled or circuit open")
	case errors.Is(err, ErrDryRunRequired):
		writeErr(w, http.StatusConflict, "DRY_RUN_REQUIRED", "dry_run=true must pass before real execution")
	case errors.Is(err, ErrItemArkLocked):
		writeErr(w, http.StatusConflict, "ITEM_ARK_LOCKED", "item is locked by an active Ark pipeline")
	case errors.Is(err, ErrTrashConfirmReq):
		writeErr(w, http.StatusUnprocessableEntity, "TRASH_CONFIRM_REQUIRED", "待执行项包含直删回收站条目，必须显式传入 confirm_trash=true 二次确认")
	case errors.Is(err, ErrInvalidAIJSON):
		writeErr(w, http.StatusBadRequest, "INVALID_AI_JSON", err.Error())
	case errors.Is(err, ErrArkUnreachable):
		writeErr(w, http.StatusBadGateway, "ARK_UNREACHABLE", err.Error())
	default:
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{
			"code":    code,
			"message": msg,
		},
	})
}

func decodeJSON(r *http.Request, dst any, maxBytes int64) error {
	if r.Body == nil {
		return errors.New("empty body")
	}
	defer func() { _ = r.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(r.Body, maxBytes))
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return errors.New("empty body")
	}
	return json.Unmarshal(data, dst)
}

func parsePaging(r *http.Request, defSize int) (int, int) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	if pageSize < 1 {
		pageSize = defSize
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}

func sameHostOrigin(origin, host string) bool {
	origin = strings.TrimPrefix(strings.TrimPrefix(origin, "https://"), "http://")
	if idx := strings.IndexByte(origin, '/'); idx >= 0 {
		origin = origin[:idx]
	}
	return strings.EqualFold(origin, host)
}

func (s *Server) handleGetArkDateConfig(w http.ResponseWriter, r *http.Request) {
	raw, err := s.svc.ark.GetOrganizerConfig(r.Context())
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeRawJSON(w, http.StatusOK, raw)
}

func (s *Server) handlePutArkDateConfig(w http.ResponseWriter, r *http.Request) {
	var body json.RawMessage
	if err := decodeJSON(r, &body, 64*1024); err != nil {
		writeErr(w, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON body")
		return
	}
	raw, err := s.svc.ark.PutOrganizerConfig(r.Context(), body)
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeRawJSON(w, http.StatusOK, raw)
}

func (s *Server) handlePreviewArkDate(w http.ResponseWriter, r *http.Request) {
	raw, err := s.svc.ark.PreviewOrganizer(r.Context())
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeRawJSON(w, http.StatusOK, raw)
}

func (s *Server) handleRunArkDate(w http.ResponseWriter, r *http.Request) {
	raw, err := s.svc.ark.RunOrganizer(r.Context())
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeRawJSON(w, http.StatusOK, raw)
}

func (s *Server) handleOutputIndexStats(w http.ResponseWriter, r *http.Request) {
	outCID := strings.TrimSpace(r.URL.Query().Get("output_root_cid"))
	if outCID == "" {
		if rules, err := s.svc.store.GetRules(r.Context()); err == nil {
			outCID = rules.DefaultOutputRootCID
		}
	}
	stats, err := s.svc.store.GetOutputIndexStats(r.Context(), outCID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) handleOutputIndexSync(w http.ResponseWriter, r *http.Request) {
	var req OutputIndexSyncRequest
	_ = decodeJSON(r, &req, 16*1024)
	resp, err := s.svc.SyncOutputIndex(r.Context(), req)
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func writeRawJSON(w http.ResponseWriter, code int, raw json.RawMessage) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_, _ = w.Write(raw)
}

func (s *Server) handleArkSources(w http.ResponseWriter, r *http.Request) {
	items, err := s.svc.ListArkSources(r.Context())
	if err != nil {
		handleServiceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
