package archiver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	ErrArkUnreachable = errors.New("ARK_UNREACHABLE")
)

type ArkClient struct {
	baseURL string
	token   string
	http    *http.Client
}

func NewArkClient(baseURL, token string) *ArkClient {
	return &ArkClient{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		token:   strings.TrimSpace(token),
		http: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

type ArkStatus struct {
	SchedulerPaused bool `json:"scheduler_paused"`
}

type ArkP115Settings struct {
	Enabled             bool   `json:"enabled"`
	HasCookie           bool   `json:"has_cookie"`
	CloudRootCID        string `json:"cloud_root_cid"`
	OfflineRootCID      string `json:"offline_root_cid"`
	CloudOutputCID      string `json:"cloud_output_cid"`
	CloudArchiveZoneCID string `json:"cloud_archive_zone_cid"`
	CloudArchiveCID     string `json:"cloud_archive_cid"`
	CloudFailedCID      string `json:"cloud_failed_cid"`
	CloudHistoryCID     string `json:"cloud_history_cid"`
	Governor            struct {
		CircuitOpen bool `json:"circuit_open"`
	} `json:"governor"`
}

type ArkPipeline struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	State       string `json:"state"`
	Title       string `json:"title"`
	SourcePath  string `json:"source_path"`
	TargetPath  string `json:"target_path"`
	TargetCID   string `json:"target_cid"`
	ArchivePath string `json:"archive_path"`
}

type ArkCenterState struct {
	JobID      string   `json:"job_id"`
	Mode       string   `json:"mode"`
	Status     string   `json:"status"`
	StageLabel string   `json:"stage_label"`
	Error      string   `json:"error"`
	Logs       []string `json:"logs"`
}

type ArkOrganizeTarget struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Depth  int    `json:"depth"`
}

type ArkWorkbenchConfig struct {
	JunkSHA1Blacklist []struct {
		SHA1 string `json:"sha1"`
		Name string `json:"name"`
	} `json:"junk_sha1_blacklist"`
}

type ArkExecCSVItem struct {
	ActionType string `json:"action_type"`
	SrcPath    string `json:"src_path"`
	DstPath    string `json:"dst_path"`
	FID        string `json:"fid,omitempty"`
	SrcCID     string `json:"src_cid,omitempty"`
}

type ArkExecCSVRequest struct {
	RootCID string           `json:"root_cid"`
	DryRun  bool             `json:"dry_run"`
	Items   []ArkExecCSVItem `json:"items"`
}

type ArkCSVUndoEntry struct {
	ActionType string `json:"action_type"`
	FID        string `json:"fid"`
	OldParent  string `json:"old_parent_cid"`
	OldName    string `json:"old_name"`
	NewParent  string `json:"new_parent_cid"`
	NewName    string `json:"new_name"`
	Moved      bool   `json:"moved"`
	Renamed    bool   `json:"renamed"`
}

type ArkCSVUndoLog struct {
	JobID     string            `json:"job_id"`
	RootCID   string            `json:"root_cid"`
	CreatedAt int64             `json:"created_at"`
	Entries   []ArkCSVUndoEntry `json:"entries"`
}

func (c *ArkClient) doJSON(ctx context.Context, method, path string, reqBody any, out any) (int, error) {
	var bodyReader io.Reader
	if reqBody != nil {
		b, err := json.Marshal(reqBody)
		if err != nil {
			return 0, err
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return 0, err
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrArkUnreachable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode >= 400 {
		var errWrap struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &errWrap) == nil && errWrap.Error.Code != "" {
			return resp.StatusCode, fmt.Errorf("%s: %s", errWrap.Error.Code, errWrap.Error.Message)
		}
		return resp.StatusCode, fmt.Errorf("ark HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}

func (c *ArkClient) GetStatus(ctx context.Context) (ArkStatus, error) {
	var out ArkStatus
	_, err := c.doJSON(ctx, http.MethodGet, "/api/v1/status", nil, &out)
	return out, err
}

func (c *ArkClient) GetP115Settings(ctx context.Context) (ArkP115Settings, error) {
	var out ArkP115Settings
	_, err := c.doJSON(ctx, http.MethodGet, "/api/v1/settings/p115", nil, &out)
	return out, err
}

func (c *ArkClient) ListPipelines(ctx context.Context) ([]ArkPipeline, error) {
	var out struct {
		Items []ArkPipeline `json:"items"`
	}
	_, err := c.doJSON(ctx, http.MethodGet, "/api/v1/pipelines?limit=200", nil, &out)
	return out.Items, err
}

func (c *ArkClient) ListOrganizeTargets(ctx context.Context) ([]ArkOrganizeTarget, error) {
	var out struct {
		Items []ArkOrganizeTarget `json:"items"`
	}
	_, err := c.doJSON(ctx, http.MethodGet, "/api/v1/organizer/targets", nil, &out)
	return out.Items, err
}

func (c *ArkClient) CreateTempTarget(ctx context.Context, name, cid string, depth int) (ArkOrganizeTarget, error) {
	if depth <= 0 {
		depth = 10
	}
	var out struct {
		Item ArkOrganizeTarget `json:"item"`
	}
	_, err := c.doJSON(ctx, http.MethodPost, "/api/v1/organizer/targets", map[string]any{
		"name":   name,
		"kind":   "cloud",
		"target": cid,
		"depth":  depth,
	}, &out)
	return out.Item, err
}

func (c *ArkClient) DeleteTarget(ctx context.Context, id string) error {
	_, err := c.doJSON(ctx, http.MethodDelete, "/api/v1/organizer/targets/"+url.PathEscape(id), nil, nil)
	return err
}

func (c *ArkClient) StartCenterScan(ctx context.Context, targetKey string, depth int, forceRefresh bool) error {
	payload := map[string]any{
		"target_keys":         []string{targetKey},
		"force_refresh":       forceRefresh,
		"enable_date_archive": false,
		"enable_duplicate":    false,
		"enable_junk":         false,
		"enable_classify":     false,
		"enable_empty_dir":    false,
		"enable_rename":       false,
		"enable_flatten":      false,
	}
	if depth > 0 {
		payload["depth"] = depth
	}
	_, err := c.doJSON(ctx, http.MethodPost, "/api/v1/organizer/center/scan", payload, nil)
	return err
}

func (c *ArkClient) GetCenterState(ctx context.Context) (ArkCenterState, error) {
	var out ArkCenterState
	_, err := c.doJSON(ctx, http.MethodGet, "/api/v1/organizer/center/state", nil, &out)
	return out, err
}

func (c *ArkClient) ExportSnapshot(ctx context.Context, targetKey, cid string) (*SnapshotExport, error) {
	q := url.Values{"format": {"json"}}
	if targetKey != "" {
		q.Set("target_key", targetKey)
	}
	if cid != "" {
		q.Set("cid", cid)
	}
	var out SnapshotExport
	_, err := c.doJSON(ctx, http.MethodGet, "/api/v1/organizer/center/snapshot/export?"+q.Encode(), nil, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *ArkClient) GetWorkbench(ctx context.Context) (ArkWorkbenchConfig, error) {
	var out ArkWorkbenchConfig
	_, err := c.doJSON(ctx, http.MethodGet, "/api/v1/organizer/workbench", nil, &out)
	return out, err
}

func (c *ArkClient) BlacklistSHA1(ctx context.Context, sha1, name string) error {
	_, err := c.doJSON(ctx, http.MethodPost, "/api/v1/organizer/workbench/blacklist-sha1", map[string]string{
		"sha1": sha1,
		"name": name,
	}, nil)
	return err
}

func (c *ArkClient) ExecCSV(ctx context.Context, req ArkExecCSVRequest) (string, error) {
	var out struct {
		JobID string `json:"job_id"`
	}
	_, err := c.doJSON(ctx, http.MethodPost, "/api/v1/organizer/center/exec-csv", req, &out)
	return out.JobID, err
}

func (c *ArkClient) GetCSVUndoLog(ctx context.Context) (ArkCSVUndoLog, error) {
	var out ArkCSVUndoLog
	_, err := c.doJSON(ctx, http.MethodGet, "/api/v1/organizer/center/exec-csv/undo-log", nil, &out)
	return out, err
}

func (c *ArkClient) RollbackCSV(ctx context.Context) (string, error) {
	var out struct {
		JobID string `json:"job_id"`
	}
	_, err := c.doJSON(ctx, http.MethodPost, "/api/v1/organizer/center/exec-csv/rollback", nil, &out)
	return out.JobID, err
}

func (c *ArkClient) PauseScheduler(ctx context.Context) error {
	_, err := c.doJSON(ctx, http.MethodPost, "/api/v1/scheduler/pause", nil, nil)
	return err
}

func (c *ArkClient) ResumeScheduler(ctx context.Context) error {
	_, err := c.doJSON(ctx, http.MethodPost, "/api/v1/scheduler/resume", nil, nil)
	return err
}

// WaitCenterIdle polls /api/v1/organizer/center/state until status is no longer "running".
func (c *ArkClient) WaitCenterIdle(ctx context.Context, pollInterval time.Duration) (ArkCenterState, error) {
	if pollInterval <= 0 {
		pollInterval = time.Second
	}
	for {
		st, err := c.GetCenterState(ctx)
		if err != nil {
			return st, err
		}
		if st.Status != "running" {
			return st, nil
		}
		select {
		case <-ctx.Done():
			return st, ctx.Err()
		case <-time.After(pollInterval):
		}
	}
}

func (c *ArkClient) GetOrganizerConfig(ctx context.Context) (json.RawMessage, error) {
	var out json.RawMessage
	_, err := c.doJSON(ctx, http.MethodGet, "/api/v1/organizer/config", nil, &out)
	return out, err
}

func (c *ArkClient) PutOrganizerConfig(ctx context.Context, body json.RawMessage) (json.RawMessage, error) {
	var out json.RawMessage
	_, err := c.doJSON(ctx, http.MethodPut, "/api/v1/organizer/config", body, &out)
	return out, err
}

func (c *ArkClient) PreviewOrganizer(ctx context.Context) (json.RawMessage, error) {
	var out json.RawMessage
	_, err := c.doJSON(ctx, http.MethodPost, "/api/v1/organizer/preview", nil, &out)
	return out, err
}

func (c *ArkClient) RunOrganizer(ctx context.Context) (json.RawMessage, error) {
	var out json.RawMessage
	_, err := c.doJSON(ctx, http.MethodPost, "/api/v1/organizer/run", nil, &out)
	return out, err
}

type ArkSourceRecord struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Enabled    bool   `json:"enabled"`
	ConfigJSON string `json:"config_json"`
}

func (c *ArkClient) ListSources(ctx context.Context) ([]ArkSourceRecord, error) {
	var out struct {
		Items []ArkSourceRecord `json:"items"`
	}
	_, err := c.doJSON(ctx, http.MethodGet, "/api/v1/sources", nil, &out)
	return out.Items, err
}
