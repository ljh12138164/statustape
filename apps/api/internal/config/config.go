package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type ServiceConfig struct {
	Slug            string `yaml:"slug"`
	Name            string `yaml:"name"`
	Category        string `yaml:"category"`
	ConnectorType   string `yaml:"connector_type"`
	EndpointURL     string `yaml:"endpoint_url"`
	IncidentsURL    string `yaml:"incidents_url"`
	OfficialURL     string `yaml:"official_url"`
	RelayMode       string `yaml:"relay_mode"`
	IntervalSeconds int    `yaml:"interval_seconds"`
	StaggerSeconds  int    `yaml:"stagger_seconds"`
	Enabled         bool   `yaml:"enabled"`
}

type ServicesFile struct {
	Services []ServiceConfig `yaml:"services"`
}

type Config struct {
	DatabaseURL     string
	DBMaxConns      int32
	AppAddr         string
	PublicSiteURL   string
	CORSAllowOrigin string
	CFRelayURL      string
	CFRelaySecret   string
	ForceIPv4       bool
	IndexNowKey     string
	MaxConcurrency  int
	GapBetweenJobs  time.Duration
	BootDelay       time.Duration
	Services        []ServiceConfig
}

func Load() (*Config, error) {
	cfg := &Config{
		DatabaseURL:     strings.TrimSpace(os.Getenv("DATABASE_URL")),
		DBMaxConns:      int32(envInt("DB_MAX_CONNS", 3)),
		AppAddr:         envStr("APP_ADDR", ":8092"),
		PublicSiteURL:   strings.TrimRight(envStr("PUBLIC_SITE_URL", "https://status.ljhboard.cn"), "/"),
		CORSAllowOrigin: envStr("CORS_ALLOW_ORIGIN", "*"),
		CFRelayURL:      strings.TrimSpace(os.Getenv("CF_RELAY_URL")),
		CFRelaySecret:   strings.TrimSpace(os.Getenv("CF_RELAY_SECRET")),
		ForceIPv4:       !strings.EqualFold(envStr("HTTP_FORCE_IPV4", "true"), "false"),
		IndexNowKey:     strings.TrimSpace(os.Getenv("INDEXNOW_KEY")),
		MaxConcurrency:  envInt("SCHEDULER_MAX_CONCURRENCY", 1),
		GapBetweenJobs:  time.Duration(envInt("SCHEDULER_GAP_SECONDS", 2)) * time.Second,
		BootDelay:       time.Duration(envInt("SCHEDULER_BOOT_DELAY_SECONDS", 2)) * time.Second,
	}
	if cfg.MaxConcurrency < 1 {
		cfg.MaxConcurrency = 1
	}

	path := strings.TrimSpace(os.Getenv("SERVICES_CONFIG_PATH"))
	if path == "" {
		path = findConfigPath()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read services config %q: %w", path, err)
	}
	var sf ServicesFile
	if err := yaml.Unmarshal(raw, &sf); err != nil {
		return nil, fmt.Errorf("parse services config %q: %w", path, err)
	}
	for i := range sf.Services {
		if sf.Services[i].IntervalSeconds <= 0 {
			sf.Services[i].IntervalSeconds = 300
		}
		if sf.Services[i].RelayMode == "" {
			sf.Services[i].RelayMode = "cf_worker"
		}
	}
	cfg.Services = sf.Services
	return cfg, nil
}

func findConfigPath() string {
	candidates := []string{
		"config/services.yaml",
		"apps/api/config/services.yaml",
		"/app/config/services.yaml",
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "config", "services.yaml")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "config/services.yaml"
}

func envStr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}
