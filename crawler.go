package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"time"

	clickhouse "github.com/ClickHouse/clickhouse-go/v2"
)

// Struct definitions should match the metrics_json.go file
type SystemMetrics struct {
	Timestamp string           `json:"timestamp"`
	Host      HostInfo         `json:"host"`
	CPU       CPUMetrics       `json:"cpu"`
	Memory    MemoryMetrics    `json:"memory"`
	Disk      DiskMetrics      `json:"disk"`
	Network   []NetworkMetrics `json:"network"`
}

type HostInfo struct {
	Hostname   string              `json:"hostname"`
	HostID     string              `json:"host_id"`
	
}

type CPUMetrics struct {
	TotalUsage float64 `json:"total_usage_percent"`
}

type MemoryMetrics struct {
	
	UsagePercent float64     `json:"usage_percent"`
	
}


type DiskMetrics struct {
	UsagePercent float64 `json:"usage_percent"`
	Path         string  `json:"path"`
}

type NetworkMetrics struct {
	InterfaceName string `json:"interface_name"`
	BytesSentMB   uint64 `json:"bytes_sent_mb"`
	BytesRecvMB   uint64 `json:"bytes_recv_mb"`
	MACAddress    string `json:"mac_address"`
}

func main() {
	fmt.Println("Starting metrics uploader (every 5 minutes)...")
	cfg, err := LoadConfig("config.json")
	if err != nil {
		fmt.Errorf("failed to load config: %v", err)
	}
	addr := fmt.Sprintf("%s:%d", cfg.ClickHouse.Host, cfg.ClickHouse.Port)

	// Create ClickHouse connection (localhost:9000)
	conn, err := clickhouse.Open(&clickhouse.Options{
		Addr: []string{addr},
		Auth: clickhouse.Auth{
			Database: cfg.ClickHouse.Database,
			Username: cfg.ClickHouse.Username,
			Password: cfg.ClickHouse.Password,
		},
	})
	if err != nil {
		fmt.Errorf("failed to connect to ClickHouse: %v", err)
	}
	defer conn.Close()

	for {
		fmt.Println("\n[INFO] Checking for metric files to upload...")
		uploadMetrics(conn)
		fmt.Println("[INFO] Waiting 5 minutes before next batch...")
		uploadInterval := time.Duration(cfg.UploadIntervalSec) * time.Second
		time.Sleep(uploadInterval)
	}
}

func uploadMetrics(conn clickhouse.Conn) {
	cfg, err := LoadConfig("config.json")
	if err != nil {
		fmt.Errorf("failed to load config: %v", err)
	}
	metricsDir := cfg.MetricsDir 
	files, err := filepath.Glob(filepath.Join(metricsDir, "*.json"))
	if err != nil {
		fmt.Printf("Error reading directory: %v\n", err)
		return
	}

	for _, file := range files {
		fmt.Printf("[INFO] Reading file: %s\n", file)
		data, err := ioutil.ReadFile(file)
		if err != nil {
			fmt.Printf("Error reading file %s: %v\n", file, err)
			continue
		}

		// Parse JSON
		var jsonData map[string]interface{}
		if err := json.Unmarshal(data, &jsonData); err != nil {
			fmt.Printf("Error parsing JSON in %s: %v\n", file, err)
			continue
		}

		metricsArr, ok := jsonData["metrics"].([]interface{})
		if !ok {
			fmt.Printf("No metrics found in %s\n", file)
			continue
		}
		// Prepare batch
		batch, err := conn.PrepareBatch(context.Background(), "INSERT INTO system_metrics")
		if err != nil {
			fmt.Printf("Error preparing batch: %v\n", err)
			continue
		}

		// Insert metrics into ClickHouse
		for _, m := range metricsArr {
			jsonBytes, _ := json.Marshal(m)
			var metric SystemMetrics
			json.Unmarshal(jsonBytes, &metric)


			for _, netMetric := range metric.Network {
				err = batch.Append(
					metric.Timestamp,
					metric.Host.Hostname,
					metric.Host.HostID,
					metric.CPU.TotalUsage,
					metric.Memory.UsagePercent,
					metric.Disk.UsagePercent,
					netMetric.InterfaceName,
					netMetric.BytesSentMB,
					netMetric.BytesRecvMB,
					netMetric.MACAddress,
				)
				if err != nil {
					fmt.Printf("Append error: %v\n", err)
				}
			
			}
		}
			
		// Sending  batch
		if err := batch.Send(); err != nil {
			fmt.Printf("[ERROR] Failed to send batch for %s: %v\n", file, err)
			continue
		}

		fmt.Printf("[UPLOAD] Successfully inserted metrics from %s\n", file)

		// Delete file after successful processing
		if err := os.Remove(file); err == nil {
			fmt.Printf("[CLEANUP] Deleted file: %s\n", file)
		}
	}
}




