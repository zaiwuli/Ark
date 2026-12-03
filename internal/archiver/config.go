package archiver

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
)

const AppVersion = "1.0.0"

type Config struct {
	ListenAddr   string
	ArkBaseURL   string
	ArkToken     string
	AccessToken  string
	NoAuth       bool
	DataDir      string
	SecretKeyHex string
	MemLimitMB   int
	Timezone     string
	LogLevel     string
}

func LoadConfig() Config {
	dataDir := envStr("ARCHIVER_DATA_DIR", envStr("ARK_DATA_DIR", "/config"))
	arkBaseURL := strings.TrimRight(envStr("ARCHIVER_ARK_BASE_URL", ""), "/")
	if arkBaseURL == "" {
		arkListen := envStr("ARK_LISTEN_ADDR", ":5656")
		port := extractPort(arkListen, "5656")
		arkBaseURL = "http://127.0.0.1:" + port
	}

	accessToken := strings.TrimSpace(os.Getenv("ARCHIVER_ACCESS_TOKEN"))
	noAuth := envBool("ARCHIVER_NO_AUTH", true)
	if accessToken != "" {
		noAuth = false
	}

	return Config{
		ListenAddr:   envStr("ARCHIVER_LISTEN_ADDR", ":5657"),
		ArkBaseURL:   arkBaseURL,
		ArkToken:     strings.TrimSpace(os.Getenv("ARCHIVER_ARK_TOKEN")),
		AccessToken:  accessToken,
		NoAuth:       noAuth,
		DataDir:      dataDir,
		SecretKeyHex: strings.TrimSpace(os.Getenv("ARK_SECRET_KEY")),
		MemLimitMB:   envInt("ARCHIVER_MEM_LIMIT_MB", 32),
		Timezone:     envStr("TZ", "Asia/Shanghai"),
		LogLevel:     strings.ToLower(envStr("ARCHIVER_LOG_LEVEL", "info")),
	}
}

func (c Config) DBPath() string {
	return filepath.Join(c.DataDir, "archiver.db")
}

func (c Config) ArkDBPath() string {
	return filepath.Join(c.DataDir, "ark.db")
}

func (c Config) SecretKeyPath() string {
	return filepath.Join(c.DataDir, "secret.key")
}

func (c Config) ApplyRuntimeTuning() {
	if c.MemLimitMB > 0 {
		debug.SetMemoryLimit(int64(c.MemLimitMB) << 20)
	}
	if strings.TrimSpace(os.Getenv("GOGC")) == "" {
		debug.SetGCPercent(50)
	}
}

func extractPort(listenAddr, fallback string) string {
	listenAddr = strings.TrimSpace(listenAddr)
	if listenAddr == "" {
		return fallback
	}
	if idx := strings.LastIndexByte(listenAddr, ':'); idx >= 0 && idx+1 < len(listenAddr) {
		p := strings.TrimSpace(listenAddr[idx+1:])
		if _, err := strconv.Atoi(p); err == nil {
			return p
		}
	}
	return fallback
}

func envStr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func envBool(key string, fallback bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if v == "" {
		return fallback
	}
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func (c Config) HealthcheckURL() string {
	port := extractPort(c.ListenAddr, "5657")
	return fmt.Sprintf("http://127.0.0.1:%s/health/live", port)
}
