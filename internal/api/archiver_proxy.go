package api

import (
	"encoding/json"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

func newArchiverProxy(rawTarget string) http.Handler {
	rawTarget = strings.TrimSpace(rawTarget)
	if rawTarget == "" {
		rawTarget = "http://127.0.0.1:5657"
	}
	targetURL, err := url.Parse(rawTarget)
	if err != nil || targetURL.Scheme == "" || targetURL.Host == "" {
		targetURL, _ = url.Parse("http://127.0.0.1:5657")
	}

	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(targetURL)
			pr.Out.Host = pr.In.Host

			trimmed := strings.TrimPrefix(pr.In.URL.Path, "/archiver")
			if trimmed == "" {
				trimmed = "/"
			}
			pr.Out.URL.Path = trimmed
			pr.Out.URL.RawPath = ""

			pr.SetXForwarded()
			pr.Out.Header.Set("X-Forwarded-Prefix", "/archiver")
		},
		ModifyResponse: func(resp *http.Response) error {
			resp.Header.Del("X-Frame-Options")
			resp.Header.Del("X-Content-Type-Options")
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, _ error) {
			if strings.HasPrefix(r.URL.Path, "/api/") ||
				strings.HasPrefix(r.URL.Path, "/health/") ||
				strings.HasPrefix(r.URL.Path, "/archiver/api/") ||
				strings.HasPrefix(r.URL.Path, "/archiver/health/") {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusServiceUnavailable)
				_ = json.NewEncoder(w).Encode(map[string]string{
					"error":   "ARCHIVER_UNAVAILABLE",
					"message": "整理与归档中心服务暂不可用",
				})
				return
			}

			isLight := r.URL.Query().Get("theme") == "light"
			bg := "#0d1117"
			cardBg := "#161b22"
			border := "#30363d"
			fg := "#e6edf3"
			muted := "#8b949e"
			btnBg := "#238636"
			btnFg := "#ffffff"
			if isLight {
				bg = "#f6f8fa"
				cardBg = "#ffffff"
				border = "#d0d7de"
				fg = "#1f2328"
				muted = "#656d76"
				btnBg = "#1f883d"
			}

			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>整理与归档中心暂不可用</title>
  <style>
    * { box-sizing: border-box; }
    body {
      margin: 0;
      min-height: 100vh;
      display: flex;
      align-items: center;
      justify-content: center;
      padding: 20px;
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
      background: ` + bg + `;
      color: ` + fg + `;
    }
    .card {
      width: 100%;
      max-width: 420px;
      padding: 24px;
      border-radius: 12px;
      background: ` + cardBg + `;
      border: 1px solid ` + border + `;
      text-align: center;
    }
    h1 { margin: 0 0 8px; font-size: 18px; }
    p { margin: 0 0 18px; font-size: 14px; line-height: 1.5; color: ` + muted + `; }
    button {
      border: 0;
      border-radius: 8px;
      padding: 9px 18px;
      font-size: 14px;
      font-weight: 500;
      cursor: pointer;
      background: ` + btnBg + `;
      color: ` + btnFg + `;
    }
  </style>
</head>
<body>
  <div class="card">
    <h1>整理与归档中心暂不可用</h1>
    <p>后端归档服务尚未就绪或已停止，请稍后重试。</p>
    <button type="button" onclick="window.location.reload()">重新加载</button>
  </div>
</body>
</html>`))
		},
	}
}
