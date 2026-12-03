package archiver

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/zaiwuli/Ark/internal/store"
	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("not found")

type Store struct {
	db *sql.DB

	arkCookieMu        sync.Mutex
	arkCookieUpdatedAt int64
	arkCookieCached    string
}

func OpenStore(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, err
	}
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) Ping(ctx context.Context) error {
	if s == nil || s.db == nil {
		return errors.New("db nil")
	}
	return s.db.PingContext(ctx)
}

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS plans (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			target_key TEXT NOT NULL,
			root_cid TEXT NOT NULL,
			output_root_cid TEXT NOT NULL DEFAULT '',
			recent_days INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL,
			snapshot_file_count INTEGER NOT NULL DEFAULT 0,
			dry_run_passed INTEGER NOT NULL DEFAULT 0,
			last_dry_run_at INTEGER NOT NULL DEFAULT 0,
			last_run_id TEXT NOT NULL DEFAULT '',
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS plan_snapshots (
			plan_id TEXT PRIMARY KEY REFERENCES plans(id) ON DELETE CASCADE,
			snapshot_json TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS plan_items (
			id TEXT PRIMARY KEY,
			plan_id TEXT NOT NULL REFERENCES plans(id) ON DELETE CASCADE,
			action_type TEXT NOT NULL,
			exec_phase INTEGER NOT NULL,
			category TEXT NOT NULL,
			sub_bucket TEXT NOT NULL DEFAULT '',
			src_path TEXT NOT NULL,
			dst_path TEXT NOT NULL,
			suggested_dst_path TEXT NOT NULL,
			fid TEXT NOT NULL,
			src_cid TEXT NOT NULL,
			sha1 TEXT NOT NULL DEFAULT '',
			size_bytes INTEGER NOT NULL DEFAULT 0,
			is_dir INTEGER NOT NULL DEFAULT 0,
			child_count INTEGER NOT NULL DEFAULT 0,
			confidence TEXT NOT NULL,
			review_required INTEGER NOT NULL DEFAULT 0,
			review_reason TEXT NOT NULL DEFAULT '',
			decision_status TEXT NOT NULL,
			rollbackable INTEGER NOT NULL DEFAULT 1,
			ark_locked INTEGER NOT NULL DEFAULT 0,
			rule_reason TEXT NOT NULL DEFAULT '',
			group_key TEXT NOT NULL DEFAULT '',
			ai_suggestion_json TEXT NOT NULL DEFAULT '',
			sort_order INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE INDEX IF NOT EXISTS idx_plan_items_plan ON plan_items(plan_id, sort_order);`,
		`CREATE INDEX IF NOT EXISTS idx_plan_items_filter ON plan_items(plan_id, review_required, review_reason, category, decision_status);`,
		`CREATE TABLE IF NOT EXISTS runs (
			run_id TEXT PRIMARY KEY,
			plan_id TEXT NOT NULL DEFAULT '',
			mode TEXT NOT NULL,
			status TEXT NOT NULL,
			phase INTEGER NOT NULL DEFAULT 0,
			batch_cur INTEGER NOT NULL DEFAULT 0,
			batch_total INTEGER NOT NULL DEFAULT 0,
			progress_cur INTEGER NOT NULL DEFAULT 0,
			progress_total INTEGER NOT NULL DEFAULT 0,
			stage_label TEXT NOT NULL DEFAULT '',
			summary_json TEXT NOT NULL DEFAULT '{}',
			logs_json TEXT NOT NULL DEFAULT '[]',
			errors_json TEXT NOT NULL DEFAULT '[]',
			started_at INTEGER NOT NULL,
			finished_at INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE INDEX IF NOT EXISTS idx_runs_plan ON runs(plan_id, started_at DESC);`,
		`CREATE TABLE IF NOT EXISTS run_undo_batches (
			id TEXT PRIMARY KEY,
			run_id TEXT NOT NULL REFERENCES runs(run_id) ON DELETE CASCADE,
			batch_index INTEGER NOT NULL,
			root_cid TEXT NOT NULL,
			undo_json TEXT NOT NULL,
			created_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_undo_batches_run ON run_undo_batches(run_id, batch_index DESC);`,
		`CREATE TABLE IF NOT EXISTS run_trash_audit (
			id TEXT PRIMARY KEY,
			run_id TEXT NOT NULL REFERENCES runs(run_id) ON DELETE CASCADE,
			fid TEXT NOT NULL,
			src_cid TEXT NOT NULL,
			name TEXT NOT NULL,
			src_path TEXT NOT NULL,
			sha1 TEXT NOT NULL DEFAULT '',
			size_bytes INTEGER NOT NULL DEFAULT 0,
			reason TEXT NOT NULL DEFAULT '',
			sha1_synced INTEGER NOT NULL DEFAULT 0,
			deleted_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_trash_audit_run ON run_trash_audit(run_id, deleted_at ASC);`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value_json TEXT NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS schedules (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			enabled INTEGER NOT NULL DEFAULT 0,
			cron_expr TEXT NOT NULL,
			target_key TEXT NOT NULL DEFAULT '',
			target_cid TEXT NOT NULL,
			output_root_cid TEXT NOT NULL DEFAULT '',
			recent_days INTEGER NOT NULL DEFAULT 0,
			depth INTEGER NOT NULL DEFAULT 10,
			policy TEXT NOT NULL DEFAULT 'auto_safe_only',
			max_auto_items INTEGER NOT NULL DEFAULT 2000,
			pause_ark_scheduler INTEGER NOT NULL DEFAULT 0,
			last_run_at INTEGER NOT NULL DEFAULT 0,
			last_status TEXT NOT NULL DEFAULT '',
			last_plan_id TEXT NOT NULL DEFAULT '',
			last_summary TEXT NOT NULL DEFAULT '',
			next_run_at INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE TABLE IF NOT EXISTS archived_sha1_index (
			sha1 TEXT NOT NULL,
			output_root_cid TEXT NOT NULL,
			dst_path TEXT NOT NULL,
			name TEXT NOT NULL,
			size_bytes INTEGER NOT NULL DEFAULT 0,
			updated_at INTEGER NOT NULL,
			PRIMARY KEY (output_root_cid, sha1)
		);`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	// Smoothly add V1.1/V1.4 columns for existing archiver.db files.
	_, _ = s.db.Exec(`ALTER TABLE plan_items ADD COLUMN ai_suggestion_json TEXT NOT NULL DEFAULT ''`)
	_, _ = s.db.Exec(`ALTER TABLE plans ADD COLUMN output_root_cid TEXT NOT NULL DEFAULT ''`)
	_, _ = s.db.Exec(`ALTER TABLE plans ADD COLUMN recent_days INTEGER NOT NULL DEFAULT 0`)
	_, _ = s.db.Exec(`ALTER TABLE schedules ADD COLUMN output_root_cid TEXT NOT NULL DEFAULT ''`)
	_, _ = s.db.Exec(`ALTER TABLE schedules ADD COLUMN recent_days INTEGER NOT NULL DEFAULT 0`)
	return nil
}

func NewID(prefix string) string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s_%d_%s", prefix, time.Now().Unix(), hex.EncodeToString(b[:4]))
}

// ReadArkP115Cookie opens ark.db in strict read-only mode, reads p115.config, and decrypts via store.NewSealer.
func (s *Store) ReadArkP115Cookie(ctx context.Context, arkDBPath, secretKeyPath, secretKeyHex string) (string, bool, error) {
	if _, err := os.Stat(arkDBPath); err != nil {
		return "", false, err
	}
	dsn := fmt.Sprintf("file:%s?mode=ro&_busy_timeout=5000", arkDBPath)
	roDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = roDB.Close() }()

	var stored string
	var encFlag int
	var updatedAt int64
	err = roDB.QueryRowContext(ctx, `SELECT value_json, encrypted, updated_at FROM settings WHERE key = 'p115.config'`).
		Scan(&stored, &encFlag, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}

	s.arkCookieMu.Lock()
	if updatedAt == s.arkCookieUpdatedAt && s.arkCookieCached != "" {
		c := s.arkCookieCached
		s.arkCookieMu.Unlock()
		return c, false, nil
	}
	s.arkCookieMu.Unlock()

	if encFlag == 1 {
		sealer, err := store.NewSealer(secretKeyPath, secretKeyHex)
		if err != nil {
			return "", false, fmt.Errorf("init sealer: %w", err)
		}
		opened, err := sealer.Open(stored)
		if err != nil {
			return "", false, fmt.Errorf("decrypt p115.config: %w", err)
		}
		stored = opened
	}
	var cfg struct {
		Enabled bool   `json:"enabled"`
		Cookie  string `json:"cookie"`
	}
	if err := json.Unmarshal([]byte(stored), &cfg); err != nil {
		return "", false, err
	}

	s.arkCookieMu.Lock()
	changed := s.arkCookieUpdatedAt != 0 && s.arkCookieUpdatedAt != updatedAt
	s.arkCookieUpdatedAt = updatedAt
	s.arkCookieCached = strings.TrimSpace(cfg.Cookie)
	s.arkCookieMu.Unlock()

	return strings.TrimSpace(cfg.Cookie), changed, nil
}

func (s *Store) GetRules(ctx context.Context) (RuleConfig, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value_json FROM settings WHERE key = 'rules'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		cfg := DefaultRuleConfig()
		cfg.Normalize()
		return cfg, nil
	}
	if err != nil {
		return RuleConfig{}, err
	}
	var cfg RuleConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		def := DefaultRuleConfig()
		def.Normalize()
		return def, nil
	}
	cfg.Normalize()
	return cfg, nil
}

func (s *Store) SaveRules(ctx context.Context, cfg RuleConfig) (RuleConfig, error) {
	cfg.Normalize()
	raw, err := json.Marshal(cfg)
	if err != nil {
		return RuleConfig{}, err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO settings(key, value_json, updated_at) VALUES('rules', ?, ?)
		ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at
	`, string(raw), time.Now().Unix())
	return cfg, err
}

func (s *Store) ResetCategories(ctx context.Context) (RuleConfig, error) {
	cfg, err := s.GetRules(ctx)
	if err != nil {
		cfg = DefaultRuleConfig()
	}
	cfg.Categories = DefaultCategories()
	cfg.AuthorRules = DefaultRuleConfig().AuthorRules
	return s.SaveRules(ctx, cfg)
}

func (s *Store) CreatePlan(ctx context.Context, plan PlanSummary, snap *SnapshotExport, items []PlanItem) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO plans(id, name, target_key, root_cid, output_root_cid, recent_days, status, snapshot_file_count, dry_run_passed, last_dry_run_at, last_run_id, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, plan.ID, plan.Name, plan.TargetKey, plan.RootCID, plan.OutputRootCID, plan.RecentDays, plan.Status, plan.SnapshotFileCount,
		boolInt(plan.DryRunPassed), plan.LastDryRunAt, plan.LastRunID, plan.CreatedAt, plan.UpdatedAt)
	if err != nil {
		return err
	}

	if snap != nil {
		snapBytes, err := json.Marshal(snap)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO plan_snapshots(plan_id, snapshot_json) VALUES(?, ?)`, plan.ID, string(snapBytes)); err != nil {
			return err
		}
	}

	if err := insertPlanItemsTx(ctx, tx, plan.ID, items); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ReplacePlanItems(ctx context.Context, planID string, status string, items []PlanItem) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM plan_items WHERE plan_id = ?`, planID); err != nil {
		return err
	}
	if err := insertPlanItemsTx(ctx, tx, planID, items); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE plans SET status = ?, dry_run_passed = 0, updated_at = ? WHERE id = ?`,
		status, time.Now().Unix(), planID); err != nil {
		return err
	}
	return tx.Commit()
}

func insertPlanItemsTx(ctx context.Context, tx *sql.Tx, planID string, items []PlanItem) error {
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO plan_items(
			id, plan_id, action_type, exec_phase, category, sub_bucket,
			src_path, dst_path, suggested_dst_path, fid, src_cid, sha1,
			size_bytes, is_dir, child_count, confidence, review_required,
			review_reason, decision_status, rollbackable, ark_locked, rule_reason,
			group_key, ai_suggestion_json, sort_order
		) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
	`)
	if err != nil {
		return err
	}
	defer func() { _ = stmt.Close() }()

	for i, it := range items {
		aiJSON := ""
		if it.AISuggestion != nil {
			if b, err := json.Marshal(it.AISuggestion); err == nil {
				aiJSON = string(b)
			}
		}
		if _, err := stmt.ExecContext(ctx,
			it.ID, planID, it.ActionType, it.ExecPhase, it.Category, it.SubBucket,
			it.SrcPath, it.DstPath, it.SuggestedDstPath, it.FID, it.SrcCID, it.SHA1,
			it.SizeBytes, boolInt(it.IsDir), it.ChildCount, it.Confidence, boolInt(it.ReviewRequired),
			it.ReviewReason, it.DecisionStatus, boolInt(it.Rollbackable), boolInt(it.ArkLocked),
			it.RuleReason, it.GroupKey, aiJSON, i,
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) GetPlanSnapshot(ctx context.Context, planID string) (*SnapshotExport, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT snapshot_json FROM plan_snapshots WHERE plan_id = ?`, planID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var snap SnapshotExport
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

func (s *Store) GetLatestSnapshotByRootCID(ctx context.Context, rootCID string) (*SnapshotExport, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `
		SELECT ps.snapshot_json
		FROM plan_snapshots ps
		JOIN plans p ON p.id = ps.plan_id
		WHERE p.root_cid = ?
		ORDER BY p.updated_at DESC
		LIMIT 1
	`, rootCID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var snap SnapshotExport
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

func (s *Store) GetPlan(ctx context.Context, planID string) (PlanSummary, error) {
	var p PlanSummary
	var dryPassed int
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, target_key, root_cid, output_root_cid, recent_days, status, snapshot_file_count, dry_run_passed, last_dry_run_at, last_run_id, created_at, updated_at
		FROM plans WHERE id = ?
	`, planID).Scan(&p.ID, &p.Name, &p.TargetKey, &p.RootCID, &p.OutputRootCID, &p.RecentDays, &p.Status, &p.SnapshotFileCount,
		&dryPassed, &p.LastDryRunAt, &p.LastRunID, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return PlanSummary{}, ErrNotFound
	}
	if err != nil {
		return PlanSummary{}, err
	}
	p.DryRunPassed = dryPassed == 1
	if err := s.fillPlanCounts(ctx, &p); err != nil {
		return PlanSummary{}, err
	}
	return p, nil
}

func (s *Store) ListPlans(ctx context.Context, page, pageSize int) ([]PlanSummary, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM plans`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, target_key, root_cid, output_root_cid, recent_days, status, snapshot_file_count, dry_run_passed, last_dry_run_at, last_run_id, created_at, updated_at
		FROM plans ORDER BY created_at DESC LIMIT ? OFFSET ?
	`, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]PlanSummary, 0)
	for rows.Next() {
		var p PlanSummary
		var dryPassed int
		if err := rows.Scan(&p.ID, &p.Name, &p.TargetKey, &p.RootCID, &p.OutputRootCID, &p.RecentDays, &p.Status, &p.SnapshotFileCount,
			&dryPassed, &p.LastDryRunAt, &p.LastRunID, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, 0, err
		}
		p.DryRunPassed = dryPassed == 1
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	for i := range out {
		if err := s.fillPlanCounts(ctx, &out[i]); err != nil {
			return nil, 0, err
		}
	}
	return out, total, nil
}

func (s *Store) fillPlanCounts(ctx context.Context, p *PlanSummary) error {
	p.CategoryCounts = map[string]int{}
	p.ReviewReasonCounts = map[string]int{}

	rows, err := s.db.QueryContext(ctx, `
		SELECT category, review_reason, action_type, decision_status, ark_locked, review_required, COUNT(*)
		FROM plan_items WHERE plan_id = ?
		GROUP BY category, review_reason, action_type, decision_status, ark_locked, review_required
	`, p.ID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var cat, reason, action, status string
		var locked, revReq, cnt int
		if err := rows.Scan(&cat, &reason, &action, &status, &locked, &revReq, &cnt); err != nil {
			return err
		}
		p.TotalItems += cnt
		p.CategoryCounts[cat] += cnt
		if locked == 1 {
			p.ArkLockedCount += cnt
		}
		if status == "skipped" {
			p.SkippedCount += cnt
		}
		if status == "pending_review" {
			p.ReviewPendingCount += cnt
			if reason != "" {
				p.ReviewReasonCounts[reason] += cnt
			}
		}
		if (status == "auto_ready" || status == "approved") && locked == 0 {
			if action == "trash" {
				p.ReadyTrashCount += cnt
			} else {
				p.ReadyMoveCount += cnt
			}
		}
	}
	return rows.Err()
}

func (s *Store) DeletePlan(ctx context.Context, planID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM plans WHERE id = ?`, planID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdatePlanMeta(ctx context.Context, planID, status string, dryRunPassed *bool, lastDryRunAt *int64, lastRunID *string) error {
	sets := []string{"updated_at = ?"}
	args := []any{time.Now().Unix()}
	if status != "" {
		sets = append(sets, "status = ?")
		args = append(args, status)
	}
	if dryRunPassed != nil {
		sets = append(sets, "dry_run_passed = ?")
		args = append(args, boolInt(*dryRunPassed))
	}
	if lastDryRunAt != nil {
		sets = append(sets, "last_dry_run_at = ?")
		args = append(args, *lastDryRunAt)
	}
	if lastRunID != nil {
		sets = append(sets, "last_run_id = ?")
		args = append(args, *lastRunID)
	}
	args = append(args, planID)
	_, err := s.db.ExecContext(ctx, "UPDATE plans SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...)
	return err
}

func (s *Store) ListPlanItems(ctx context.Context, planID string, q ItemQuery) ([]PlanItem, int, error) {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PageSize < 1 {
		q.PageSize = 50
	}
	if q.PageSize > 200 {
		q.PageSize = 200
	}

	where := []string{"plan_id = ?"}
	args := []any{planID}
	if q.ReviewOnly {
		where = append(where, "review_required = 1")
	}
	if q.ReviewReason != "" {
		where = append(where, "review_reason = ?")
		args = append(args, q.ReviewReason)
	}
	if q.Category != "" {
		where = append(where, "category = ?")
		args = append(args, q.Category)
	}
	if q.ActionType != "" {
		where = append(where, "action_type = ?")
		args = append(args, q.ActionType)
	}
	if q.DecisionStatus != "" {
		where = append(where, "decision_status = ?")
		args = append(args, q.DecisionStatus)
	}
	if q.ArkLocked != nil {
		where = append(where, "ark_locked = ?")
		args = append(args, boolInt(*q.ArkLocked))
	}
	if kw := strings.TrimSpace(q.Query); kw != "" {
		where = append(where, "(src_path LIKE ? OR dst_path LIKE ? OR rule_reason LIKE ?)")
		like := "%" + kw + "%"
		args = append(args, like, like, like)
	}

	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM plan_items WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	queryArgs := append(append([]any{}, args...), q.PageSize, (q.Page-1)*q.PageSize)
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, plan_id, action_type, exec_phase, category, sub_bucket,
		       src_path, dst_path, suggested_dst_path, fid, src_cid, sha1,
		       size_bytes, is_dir, child_count, confidence, review_required,
		       review_reason, decision_status, rollbackable, ark_locked, rule_reason, group_key, ai_suggestion_json
		FROM plan_items WHERE `+whereSQL+` ORDER BY sort_order ASC LIMIT ? OFFSET ?
	`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	items, err := scanPlanItems(rows)
	return items, total, err
}

func (s *Store) ListAllPlanItems(ctx context.Context, planID string) ([]PlanItem, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, plan_id, action_type, exec_phase, category, sub_bucket,
		       src_path, dst_path, suggested_dst_path, fid, src_cid, sha1,
		       size_bytes, is_dir, child_count, confidence, review_required,
		       review_reason, decision_status, rollbackable, ark_locked, rule_reason, group_key, ai_suggestion_json
		FROM plan_items WHERE plan_id = ? ORDER BY sort_order ASC
	`, planID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return scanPlanItems(rows)
}

func (s *Store) GetPlanItem(ctx context.Context, planID, itemID string) (PlanItem, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, plan_id, action_type, exec_phase, category, sub_bucket,
		       src_path, dst_path, suggested_dst_path, fid, src_cid, sha1,
		       size_bytes, is_dir, child_count, confidence, review_required,
		       review_reason, decision_status, rollbackable, ark_locked, rule_reason, group_key, ai_suggestion_json
		FROM plan_items WHERE plan_id = ? AND id = ?
	`, planID, itemID)
	if err != nil {
		return PlanItem{}, err
	}
	defer func() { _ = rows.Close() }()
	items, err := scanPlanItems(rows)
	if err != nil {
		return PlanItem{}, err
	}
	if len(items) == 0 {
		return PlanItem{}, ErrNotFound
	}
	return items[0], nil
}

func (s *Store) UpdatePlanItem(ctx context.Context, it PlanItem) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE plan_items SET
			action_type = ?, exec_phase = ?, category = ?, sub_bucket = ?,
			dst_path = ?, decision_status = ?, rollbackable = ?, ark_locked = ?, rule_reason = ?
		WHERE plan_id = ? AND id = ?
	`, it.ActionType, it.ExecPhase, it.Category, it.SubBucket,
		it.DstPath, it.DecisionStatus, boolInt(it.Rollbackable), boolInt(it.ArkLocked), it.RuleReason,
		it.PlanID, it.ID)
	return err
}

func (s *Store) UpdatePlanItemAISuggestion(ctx context.Context, planID, itemID string, sug *AISuggestion) error {
	raw := ""
	if sug != nil {
		b, err := json.Marshal(sug)
		if err != nil {
			return err
		}
		raw = string(b)
	}
	_, err := s.db.ExecContext(ctx, `UPDATE plan_items SET ai_suggestion_json = ? WHERE plan_id = ? AND id = ?`,
		raw, planID, itemID)
	return err
}

func (s *Store) UpdatePlanItemExecution(ctx context.Context, planID, itemID, decisionStatus string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE plan_items SET decision_status = ? WHERE plan_id = ? AND id = ?`,
		decisionStatus, planID, itemID)
	return err
}

func scanPlanItems(rows *sql.Rows) ([]PlanItem, error) {
	out := make([]PlanItem, 0)
	for rows.Next() {
		var it PlanItem
		var isDir, revReq, rollbackable, locked int
		var aiJSON string
		if err := rows.Scan(
			&it.ID, &it.PlanID, &it.ActionType, &it.ExecPhase, &it.Category, &it.SubBucket,
			&it.SrcPath, &it.DstPath, &it.SuggestedDstPath, &it.FID, &it.SrcCID, &it.SHA1,
			&it.SizeBytes, &isDir, &it.ChildCount, &it.Confidence, &revReq,
			&it.ReviewReason, &it.DecisionStatus, &rollbackable, &locked, &it.RuleReason, &it.GroupKey, &aiJSON,
		); err != nil {
			return nil, err
		}
		it.IsDir = isDir == 1
		it.ReviewRequired = revReq == 1
		it.Rollbackable = rollbackable == 1
		it.ArkLocked = locked == 1
		if aiJSON != "" {
			var sug AISuggestion
			if json.Unmarshal([]byte(aiJSON), &sug) == nil {
				it.AISuggestion = &sug
			}
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) SaveRun(ctx context.Context, run RunState) error {
	sumBytes, _ := json.Marshal(run.Summary)
	logsBytes, _ := json.Marshal(run.Logs)
	errBytes, _ := json.Marshal(run.Errors)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO runs(run_id, plan_id, mode, status, phase, batch_cur, batch_total, progress_cur, progress_total, stage_label, summary_json, logs_json, errors_json, started_at, finished_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(run_id) DO UPDATE SET
			status = excluded.status,
			phase = excluded.phase,
			batch_cur = excluded.batch_cur,
			batch_total = excluded.batch_total,
			progress_cur = excluded.progress_cur,
			progress_total = excluded.progress_total,
			stage_label = excluded.stage_label,
			summary_json = excluded.summary_json,
			logs_json = excluded.logs_json,
			errors_json = excluded.errors_json,
			finished_at = excluded.finished_at
	`, run.RunID, run.PlanID, run.Mode, run.Status, run.Phase, run.BatchCur, run.BatchTotal,
		run.ProgressCur, run.ProgressTotal, run.StageLabel, string(sumBytes), string(logsBytes),
		string(errBytes), run.StartedAt, run.FinishedAt)
	return err
}

func (s *Store) GetRun(ctx context.Context, runID string) (RunState, error) {
	var r RunState
	var sumRaw, logsRaw, errRaw string
	err := s.db.QueryRowContext(ctx, `
		SELECT run_id, plan_id, mode, status, phase, batch_cur, batch_total, progress_cur, progress_total, stage_label, summary_json, logs_json, errors_json, started_at, finished_at
		FROM runs WHERE run_id = ?
	`, runID).Scan(&r.RunID, &r.PlanID, &r.Mode, &r.Status, &r.Phase, &r.BatchCur, &r.BatchTotal,
		&r.ProgressCur, &r.ProgressTotal, &r.StageLabel, &sumRaw, &logsRaw, &errRaw, &r.StartedAt, &r.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return RunState{}, ErrNotFound
	}
	if err != nil {
		return RunState{}, err
	}
	_ = json.Unmarshal([]byte(sumRaw), &r.Summary)
	_ = json.Unmarshal([]byte(logsRaw), &r.Logs)
	_ = json.Unmarshal([]byte(errRaw), &r.Errors)
	if r.Logs == nil {
		r.Logs = []string{}
	}
	return r, nil
}

func (s *Store) ListRuns(ctx context.Context, planID string, page, pageSize int) ([]RunState, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 20
	}
	where := "1=1"
	args := []any{}
	if planID != "" {
		where = "plan_id = ?"
		args = append(args, planID)
	}
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM runs WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	rows, err := s.db.QueryContext(ctx, `
		SELECT run_id, plan_id, mode, status, phase, batch_cur, batch_total, progress_cur, progress_total, stage_label, summary_json, logs_json, errors_json, started_at, finished_at
		FROM runs WHERE `+where+` ORDER BY started_at DESC LIMIT ? OFFSET ?
	`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]RunState, 0)
	for rows.Next() {
		var r RunState
		var sumRaw, logsRaw, errRaw string
		if err := rows.Scan(&r.RunID, &r.PlanID, &r.Mode, &r.Status, &r.Phase, &r.BatchCur, &r.BatchTotal,
			&r.ProgressCur, &r.ProgressTotal, &r.StageLabel, &sumRaw, &logsRaw, &errRaw, &r.StartedAt, &r.FinishedAt); err != nil {
			return nil, 0, err
		}
		_ = json.Unmarshal([]byte(sumRaw), &r.Summary)
		_ = json.Unmarshal([]byte(logsRaw), &r.Logs)
		_ = json.Unmarshal([]byte(errRaw), &r.Errors)
		if r.Logs == nil {
			r.Logs = []string{}
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

type UndoBatchRecord struct {
	ID         string
	RunID      string
	BatchIndex int
	RootCID    string
	UndoJSON   string
	CreatedAt  int64
}

func (s *Store) SaveUndoBatch(ctx context.Context, rec UndoBatchRecord) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO run_undo_batches(id, run_id, batch_index, root_cid, undo_json, created_at)
		VALUES(?, ?, ?, ?, ?, ?)
	`, rec.ID, rec.RunID, rec.BatchIndex, rec.RootCID, rec.UndoJSON, rec.CreatedAt)
	return err
}

func (s *Store) ListUndoBatchesDesc(ctx context.Context, runID string) ([]UndoBatchRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, run_id, batch_index, root_cid, undo_json, created_at
		FROM run_undo_batches WHERE run_id = ? ORDER BY batch_index DESC
	`, runID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]UndoBatchRecord, 0)
	for rows.Next() {
		var rec UndoBatchRecord
		if err := rows.Scan(&rec.ID, &rec.RunID, &rec.BatchIndex, &rec.RootCID, &rec.UndoJSON, &rec.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *Store) AddTrashAudit(ctx context.Context, entry TrashAuditEntry) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO run_trash_audit(id, run_id, fid, src_cid, name, src_path, sha1, size_bytes, reason, sha1_synced, deleted_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)
	`, entry.ID, entry.RunID, entry.FID, entry.SrcCID, entry.Name, entry.SrcPath, entry.SHA1, entry.SizeBytes,
		entry.Reason, boolInt(entry.SHA1Synced), entry.DeletedAt)
	return err
}

func (s *Store) ListTrashAudit(ctx context.Context, runID string) ([]TrashAuditEntry, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, run_id, fid, src_cid, name, src_path, sha1, size_bytes, reason, sha1_synced, deleted_at
		FROM run_trash_audit WHERE run_id = ? ORDER BY deleted_at ASC
	`, runID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]TrashAuditEntry, 0)
	for rows.Next() {
		var e TrashAuditEntry
		var synced int
		if err := rows.Scan(&e.ID, &e.RunID, &e.FID, &e.SrcCID, &e.Name, &e.SrcPath, &e.SHA1, &e.SizeBytes,
			&e.Reason, &synced, &e.DeletedAt); err != nil {
			return nil, err
		}
		e.SHA1Synced = synced == 1
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) ListSchedules(ctx context.Context) ([]ScheduleConfig, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, enabled, cron_expr, target_key, target_cid, output_root_cid, recent_days, depth, policy, max_auto_items, pause_ark_scheduler,
		       last_run_at, last_status, last_plan_id, last_summary, next_run_at
		FROM schedules ORDER BY id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]ScheduleConfig, 0)
	for rows.Next() {
		var sc ScheduleConfig
		var en, pause int
		if err := rows.Scan(&sc.ID, &sc.Name, &en, &sc.CronExpr, &sc.TargetKey, &sc.TargetCID, &sc.OutputRootCID, &sc.RecentDays, &sc.Depth,
			&sc.Policy, &sc.MaxAutoItems, &pause, &sc.LastRunAt, &sc.LastStatus, &sc.LastPlanID, &sc.LastSummary, &sc.NextRunAt); err != nil {
			return nil, err
		}
		sc.Enabled = en == 1
		sc.PauseArkScheduler = pause == 1
		out = append(out, sc)
	}
	return out, rows.Err()
}

func (s *Store) GetSchedule(ctx context.Context, id string) (ScheduleConfig, error) {
	var sc ScheduleConfig
	var en, pause int
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, enabled, cron_expr, target_key, target_cid, output_root_cid, recent_days, depth, policy, max_auto_items, pause_ark_scheduler,
		       last_run_at, last_status, last_plan_id, last_summary, next_run_at
		FROM schedules WHERE id = ?
	`, id).Scan(&sc.ID, &sc.Name, &en, &sc.CronExpr, &sc.TargetKey, &sc.TargetCID, &sc.OutputRootCID, &sc.RecentDays, &sc.Depth,
		&sc.Policy, &sc.MaxAutoItems, &pause, &sc.LastRunAt, &sc.LastStatus, &sc.LastPlanID, &sc.LastSummary, &sc.NextRunAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ScheduleConfig{}, ErrNotFound
	}
	if err != nil {
		return ScheduleConfig{}, err
	}
	sc.Enabled = en == 1
	sc.PauseArkScheduler = pause == 1
	return sc, nil
}

func (s *Store) UpsertSchedule(ctx context.Context, sc ScheduleConfig) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO schedules(id, name, enabled, cron_expr, target_key, target_cid, output_root_cid, recent_days, depth, policy, max_auto_items, pause_ark_scheduler, last_run_at, last_status, last_plan_id, last_summary, next_run_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			enabled = excluded.enabled,
			cron_expr = excluded.cron_expr,
			target_key = excluded.target_key,
			target_cid = excluded.target_cid,
			output_root_cid = excluded.output_root_cid,
			recent_days = excluded.recent_days,
			depth = excluded.depth,
			policy = excluded.policy,
			max_auto_items = excluded.max_auto_items,
			pause_ark_scheduler = excluded.pause_ark_scheduler,
			last_run_at = excluded.last_run_at,
			last_status = excluded.last_status,
			last_plan_id = excluded.last_plan_id,
			last_summary = excluded.last_summary,
			next_run_at = excluded.next_run_at
	`, sc.ID, sc.Name, boolInt(sc.Enabled), sc.CronExpr, sc.TargetKey, sc.TargetCID, sc.OutputRootCID, sc.RecentDays, sc.Depth, sc.Policy,
		sc.MaxAutoItems, boolInt(sc.PauseArkScheduler), sc.LastRunAt, sc.LastStatus, sc.LastPlanID, sc.LastSummary, sc.NextRunAt)
	return err
}

func (s *Store) DeleteSchedule(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM schedules WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

type OutputSHA1Entry struct {
	SHA1      string
	DstPath   string
	Name      string
	SizeBytes int64
}

func (s *Store) UpsertOutputSHA1Index(ctx context.Context, outputRootCID string, entries []OutputSHA1Entry) (int, error) {
	if strings.TrimSpace(outputRootCID) == "" || len(entries) == 0 {
		return 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO archived_sha1_index(sha1, output_root_cid, dst_path, name, size_bytes, updated_at)
		VALUES(?, ?, ?, ?, ?, ?)
		ON CONFLICT(output_root_cid, sha1) DO UPDATE SET
			dst_path = excluded.dst_path,
			name = excluded.name,
			size_bytes = excluded.size_bytes,
			updated_at = excluded.updated_at
	`)
	if err != nil {
		return 0, err
	}
	defer func() { _ = stmt.Close() }()

	now := time.Now().Unix()
	count := 0
	for _, e := range entries {
		sha := strings.ToLower(strings.TrimSpace(e.SHA1))
		if sha == "" {
			continue
		}
		if _, err := stmt.ExecContext(ctx, sha, outputRootCID, e.DstPath, e.Name, e.SizeBytes, now); err != nil {
			return 0, err
		}
		count++
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) GetOutputSHA1Map(ctx context.Context, outputRootCID string) (map[string]string, error) {
	out := make(map[string]string)
	if strings.TrimSpace(outputRootCID) == "" {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT sha1, dst_path FROM archived_sha1_index WHERE output_root_cid = ?`, outputRootCID)
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var sha, dst string
		if err := rows.Scan(&sha, &dst); err != nil {
			return out, err
		}
		out[strings.ToLower(sha)] = dst
	}
	return out, rows.Err()
}

func (s *Store) GetOutputIndexStats(ctx context.Context, outputRootCID string) (OutputIndexStats, error) {
	st := OutputIndexStats{OutputRootCID: outputRootCID}
	if strings.TrimSpace(outputRootCID) == "" {
		return st, nil
	}
	var lastAt sql.NullInt64
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*), MAX(updated_at) FROM archived_sha1_index WHERE output_root_cid = ?
	`, outputRootCID).Scan(&st.IndexedCount, &lastAt)
	if err != nil {
		return st, err
	}
	if lastAt.Valid {
		st.LastSyncedAt = lastAt.Int64
	}
	return st, nil
}
