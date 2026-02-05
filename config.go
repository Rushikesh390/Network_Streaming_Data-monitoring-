package main

import (
	"encoding/json"
	"fmt"
	"os"
)

type ClickHouseConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Database string `json:"database"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type AppConfig struct {
	MetricsDir           string           `json:"metrics_dir"`
	CollectIntervalSec   int              `json:"collect_interval_sec"`
	UploadIntervalSec    int              `json:"upload_interval_sec"`
	BatchFileIntervalSec int              `json:"batch_file_interval_sec"`
	ClickHouse           ClickHouseConfig `json:"clickhouse"`
}

func LoadConfig(path string) (*AppConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config json: %w", err)
	}

	var cfg AppConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config json: %w", err)
	}

	if cfg.MetricsDir == "" {
		return nil, fmt.Errorf("metrics_dir cannot be empty")
	}
	if cfg.ClickHouse.Host == "" {
		return nil, fmt.Errorf("clickhouse host cannot be empty")
	}
	if cfg.ClickHouse.Port == 0 {
		return nil, fmt.Errorf("clickhouse port must be specified and non-zero")
	}
	if cfg.ClickHouse.Database == "" {
		return nil, fmt.Errorf("clickhouse database cannot be empty")
	}
 return &cfg, nil
}
