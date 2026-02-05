package main

import (
	"context"
	"fmt"
	"log"

	clickhouse "github.com/ClickHouse/clickhouse-go/v2"
)

func main() {

	cfg, err := LoadConfig("config.json")
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}
	addr := fmt.Sprintf("%s:%d", cfg.ClickHouse.Host, cfg.ClickHouse.Port)
	conn, err := clickhouse.Open(&clickhouse.Options{
		Addr: []string{addr},
		Auth: clickhouse.Auth{
			Database: cfg.ClickHouse.Database,
			Username: cfg.ClickHouse.Username,
			Password: cfg.ClickHouse.Password,
		},
	})
	if err != nil {
		log.Fatalf("failed to connect to ClickHouse: %v", err)
	}
	defer conn.Close()

	fmt.Println("Connected to ClickHouse successfully!")

	// Create table if not exists
	rawddl := `
	CREATE TABLE IF NOT EXISTS system_metrics (
		timestamp       DateTime,
		hostname        String,
		host_id         String,
		cpu_usage       Float64,
		memory_usage    Float64,
		disk_usage      Float64,
		interface_name  String,
		bytes_sent_mb   UInt64,
		bytes_recv_mb   UInt64,
		mac_addr        String

	) ENGINE = MergeTree()
	ORDER BY (host_id, timestamp)
	`
	if err := conn.Exec(context.Background(), rawddl); err != nil {
		log.Fatalf("failed to create table: %v", err)
	}

	// Create aggregated table for 5-minute intervals
	aggDDL := `
	CREATE TABLE IF NOT EXISTS system_metrics_agg (
		window_start       DateTime,
		hostname		   String,
		host_id         String,
		interface_name  String,

		avg_cpu       Float64,
		avg_memory   Float64,
		avg_disk     Float64,

		total_bytes_sent_mb   UInt64,
		total_bytes_recv_mb   UInt64
	) ENGINE = SummingMergeTree()
	ORDER BY (host_id, interface_name, window_start)
	`
	if err := conn.Exec(context.Background(), aggDDL); err != nil {
		log.Fatalf("failed to create aggregated table: %v", err)
	}

	// create materialized view to aggregate data into 5-minute intervals
	mvDDL := `
	CREATE MATERIALIZED VIEW IF NOT EXISTS system_metrics_agg_mv
		TO system_metrics_agg AS
		SELECT
			toStartOfInterval(timestamp, INTERVAL 5 MINUTE) AS window_start,
			hostname,
			host_id,
			interface_name,

			avg(cpu_usage) AS avg_cpu,
			avg(memory_usage) AS avg_memory,
			avg(disk_usage) AS avg_disk,

			sum(bytes_sent_mb) AS total_bytes_sent_mb,
			sum(bytes_recv_mb) AS total_bytes_recv_mb

		FROM system_metrics
		GROUP BY  window_start, hostname, host_id, interface_name
	`
	if err := conn.Exec(context.Background(), mvDDL); err != nil {
		log.Fatalf("failed to create materialized view: %v", err)
	}

	fmt.Println("Table 'system_metrics' ready in ClickHouse.")
}
