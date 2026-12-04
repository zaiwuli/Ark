package archiver

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

type Scheduler struct {
	svc *Service
	loc *time.Location
}

func NewScheduler(svc *Service, tz string) *Scheduler {
	loc, err := time.LoadLocation(tz)
	if err != nil || loc == nil {
		loc = time.Local
	}
	return &Scheduler{svc: svc, loc: loc}
}

func (s *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.tick(ctx, now.In(s.loc))
		}
	}
}

func (s *Scheduler) tick(ctx context.Context, now time.Time) {
	list, err := s.svc.store.ListSchedules(ctx)
	if err != nil {
		return
	}
	nowUnix := now.Unix()
	for _, sc := range list {
		if !sc.Enabled {
			continue
		}
		if sc.NextRunAt <= 0 {
			if next, ok := NextCronTime(sc.CronExpr, now); ok {
				sc.NextRunAt = next.Unix()
				_ = s.svc.store.UpsertSchedule(ctx, sc)
			}
			continue
		}
		if nowUnix >= sc.NextRunAt {
			if next, ok := NextCronTime(sc.CronExpr, now.Add(time.Minute)); ok {
				sc.NextRunAt = next.Unix()
			} else {
				sc.NextRunAt = now.Add(24 * time.Hour).Unix()
			}
			_ = s.svc.store.UpsertSchedule(ctx, sc)
			go s.ExecuteSchedule(context.Background(), sc.ID)
		}
	}
}

func (s *Scheduler) ExecuteSchedule(ctx context.Context, scheduleID string) (PlanSummary, RunState, error) {
	sc, err := s.svc.store.GetSchedule(ctx, scheduleID)
	if err != nil {
		return PlanSummary{}, RunState{}, err
	}

	resumedNeeded := false
	if sc.PauseArkScheduler {
		if st, err := s.svc.ark.GetStatus(ctx); err == nil && !st.SchedulerPaused {
			if err := s.svc.ark.PauseScheduler(ctx); err == nil {
				resumedNeeded = true
			}
		}
	}
	outCID := strings.TrimSpace(sc.OutputRootCID)
	if outCID == inPlaceOutputSentinel {
		outCID = strings.TrimSpace(sc.TargetCID)
		if outCID == "" && strings.TrimSpace(sc.TargetKey) != "" {
			if targets, tErr := s.svc.ListTargets(ctx); tErr == nil {
				for _, t := range targets {
					if t.TargetKey == sc.TargetKey && strings.TrimSpace(t.CID) != "" {
						outCID = strings.TrimSpace(t.CID)
						break
					}
				}
			}
		}
	}
	plan, run, err := s.svc.StartScan(ctx, ScanRequest{
		Name:          fmt.Sprintf("[定时] %s", sc.Name),
		TargetKey:     sc.TargetKey,
		TargetCID:     sc.TargetCID,
		OutputRootCID: outCID,
		RecentDays:    sc.RecentDays,
		Depth:         sc.Depth,
		ForceRefresh:  true,
	})
	if err != nil {
		if resumedNeeded {
			_ = s.svc.ark.ResumeScheduler(context.Background())
		}
		sc.LastRunAt = time.Now().Unix()
		sc.LastStatus = "failed"
		sc.LastSummary = "启动扫描失败: " + err.Error()
		_ = s.svc.store.UpsertSchedule(context.Background(), sc)
		return PlanSummary{}, RunState{}, err
	}

	// Wait for scan & optional auto-execution completion in background before resuming Ark scheduler.
	go func() {
		if resumedNeeded {
			defer func() {
				_ = s.svc.ark.ResumeScheduler(context.Background())
			}()
		}
		for {
			time.Sleep(time.Second)
			r, err := s.svc.store.GetRun(context.Background(), run.RunID)
			if err != nil || r.Status == "done" || r.Status == "failed" || r.Status == "cancelled" {
				if err == nil && r.Status == "done" {
					s.applySchedulePolicy(context.Background(), sc, plan.ID)
				} else {
					sc.LastRunAt = time.Now().Unix()
					sc.LastStatus = "failed"
					sc.LastPlanID = plan.ID
					sc.LastSummary = "扫描未完成"
					_ = s.svc.store.UpsertSchedule(context.Background(), sc)
				}
				return
			}
		}
	}()

	return plan, run, nil
}

func (s *Scheduler) applySchedulePolicy(ctx context.Context, sc ScheduleConfig, planID string) {
	if sc.Policy == "plan_only" {
		sc.LastRunAt = time.Now().Unix()
		sc.LastStatus = "done"
		sc.LastPlanID = planID
		sc.LastSummary = "仅生成方案，等待人工确认"
		_ = s.svc.store.UpsertSchedule(ctx, sc)
		return
	}

	items, err := s.svc.store.ListAllPlanItems(ctx, planID)
	if err != nil {
		return
	}
	var safeIDs []string
	for _, it := range items {
		// auto_safe_only: strictly high-confidence non-review items, never pending_review or low/medium trash.
		if it.ArkLocked || it.ReviewRequired || it.DecisionStatus != "auto_ready" || it.Confidence != "high" {
			continue
		}
		safeIDs = append(safeIDs, it.ID)
	}

	if sc.MaxAutoItems > 0 && len(safeIDs) > sc.MaxAutoItems {
		sc.LastRunAt = time.Now().Unix()
		sc.LastStatus = "circuit_blocked"
		sc.LastPlanID = planID
		sc.LastSummary = fmt.Sprintf("待自动执行 %d 条超过熔断上限 %d，已阻断自动执行", len(safeIDs), sc.MaxAutoItems)
		_ = s.svc.store.UpsertSchedule(ctx, sc)
		slog.Warn("schedule circuit breaker triggered", "schedule", sc.ID, "count", len(safeIDs), "limit", sc.MaxAutoItems)
		return
	}
	if len(safeIDs) == 0 {
		sc.LastRunAt = time.Now().Unix()
		sc.LastStatus = "done"
		sc.LastPlanID = planID
		sc.LastSummary = "无高置信度安全可自动执行项"
		_ = s.svc.store.UpsertSchedule(ctx, sc)
		return
	}

	// Execute dry_run first, then real exec.
	dryRun, err := s.svc.StartExecute(ctx, planID, ExecuteRequest{
		DryRun:  true,
		Scope:   "selected",
		ItemIDs: safeIDs,
	})
	if err != nil {
		sc.LastRunAt = time.Now().Unix()
		sc.LastStatus = "failed"
		sc.LastPlanID = planID
		sc.LastSummary = "预演启动失败: " + err.Error()
		_ = s.svc.store.UpsertSchedule(ctx, sc)
		return
	}
	for {
		time.Sleep(500 * time.Millisecond)
		r, err := s.svc.store.GetRun(ctx, dryRun.RunID)
		if err != nil || r.Status != "running" {
			if err != nil || r.Status != "done" {
				sc.LastRunAt = time.Now().Unix()
				sc.LastStatus = "failed"
				sc.LastPlanID = planID
				sc.LastSummary = "预演未通过，已阻断自动执行"
				_ = s.svc.store.UpsertSchedule(ctx, sc)
				return
			}
			break
		}
	}

	execRun, err := s.svc.StartExecute(ctx, planID, ExecuteRequest{
		DryRun:       false,
		Scope:        "selected",
		ItemIDs:      safeIDs,
		ConfirmTrash: true,
	})
	if err != nil {
		sc.LastRunAt = time.Now().Unix()
		sc.LastStatus = "failed"
		sc.LastPlanID = planID
		sc.LastSummary = "自动执行启动失败: " + err.Error()
		_ = s.svc.store.UpsertSchedule(ctx, sc)
		return
	}

	sc.LastRunAt = time.Now().Unix()
	sc.LastStatus = "running"
	sc.LastPlanID = planID
	sc.LastSummary = fmt.Sprintf("已触发自动执行 %d 条（run=%s）", len(safeIDs), execRun.RunID)
	_ = s.svc.store.UpsertSchedule(ctx, sc)

	// Wait for actual execution to finish so Ark scheduler stays paused throughout execution
	// and schedule status reflects the final outcome.
	for {
		time.Sleep(time.Second)
		r, err := s.svc.store.GetRun(ctx, execRun.RunID)
		if err != nil || r.Status != "running" {
			sc.LastRunAt = time.Now().Unix()
			sc.LastPlanID = planID
			if err != nil {
				sc.LastStatus = "failed"
				sc.LastSummary = fmt.Sprintf("自动执行状态查询失败（run=%s）", execRun.RunID)
			} else if r.Status == "done" {
				sc.LastStatus = "done"
				sc.LastSummary = fmt.Sprintf("自动执行完成 %d 条（run=%s）", len(safeIDs), execRun.RunID)
			} else {
				sc.LastStatus = r.Status
				sc.LastSummary = fmt.Sprintf("自动执行未完成（status=%s, run=%s）", r.Status, execRun.RunID)
			}
			_ = s.svc.store.UpsertSchedule(ctx, sc)
			return
		}
	}
}

// NextCronTime computes the next matching time for a standard 5-field cron expression (min hour dom mon dow).
func NextCronTime(expr string, from time.Time) (time.Time, bool) {
	fields := strings.Fields(strings.TrimSpace(expr))
	if len(fields) != 5 {
		return time.Time{}, false
	}
	mins, ok1 := parseCronField(fields[0], 0, 59)
	hours, ok2 := parseCronField(fields[1], 0, 23)
	doms, ok3 := parseCronField(fields[2], 1, 31)
	mons, ok4 := parseCronField(fields[3], 1, 12)
	dows, ok5 := parseCronField(fields[4], 0, 6)
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
		return time.Time{}, false
	}

	t := from.Truncate(time.Minute).Add(time.Minute)
	limit := 366 * 24 * 60
	for i := 0; i < limit; i++ {
		if mons[int(t.Month())] && doms[t.Day()] && dows[int(t.Weekday())] && hours[t.Hour()] && mins[t.Minute()] {
			return t, true
		}
		t = t.Add(time.Minute)
	}
	return time.Time{}, false
}

func parseCronField(field string, minVal, maxVal int) (map[int]bool, bool) {
	res := make(map[int]bool)
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, false
		}
		step := 1
		if slash := strings.IndexByte(part, '/'); slash >= 0 {
			s, err := strconv.Atoi(part[slash+1:])
			if err != nil || s <= 0 {
				return nil, false
			}
			step = s
			part = part[:slash]
		}
		start, end := minVal, maxVal
		if part != "*" {
			if dash := strings.IndexByte(part, '-'); dash >= 0 {
				a, err1 := strconv.Atoi(part[:dash])
				b, err2 := strconv.Atoi(part[dash+1:])
				if err1 != nil || err2 != nil || a < minVal || b > maxVal || a > b {
					return nil, false
				}
				start, end = a, b
			} else {
				v, err := strconv.Atoi(part)
				if err != nil || v < minVal || v > maxVal {
					return nil, false
				}
				start, end = v, v
			}
		}
		for v := start; v <= end; v += step {
			res[v] = true
		}
	}
	return res, len(res) > 0
}
