package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"time"

	"math"

	"github.com/shirou/gopsutil/host"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/mem"
	netutil "github.com/shirou/gopsutil/v3/net"
)

// Define structs to hold metrics data
type SystemMetrics struct {
	Timestamp string           `json:"timestamp"`
	Host      HostInfo         `json:"host"`
	CPU       CPUMetrics       `json:"cpu"`
	Memory    MemoryMetrics    `json:"memory"`
	Disk      DiskMetrics      `json:"disk"`
	Network   []NetworkMetrics `json:"network"`
}

type HostInfo struct {
	Hostname string `json:"hostname"`
	HostID string `json:"host_id"`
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
	// create a directory to store metrics file if not exists
	cfg, err := LoadConfig("config.json")
	if err != nil {
		fmt.Errorf("failed to load config: %v", err)
	}	
	metricsDir := cfg.MetricsDir
	batchInterval = time.Duration(cfg.BatchFileIntervalSec) * time.Second
	collectInterval := time.Duration(cfg.CollectIntervalSec) * time.Second
	lastFileTime = time.Now()	


	if err := os.MkdirAll(metricsDir, 0755); err != nil {
		fmt.Printf("Error creating metrics directory: %v\n", err)
		return
	}
	fmt.Println("System Metrics Collection Started...")
	fmt.Println("Saving metrics to system_metrics.json every 2 seconds...")

	// Collect metrics every 2 seconds
	for {
		metrics := collectMetrics1()
		saveToJSON(metrics, metricsDir) 

		fmt.Printf("Metrics saved at %s\n", metrics.Timestamp)
		time.Sleep(collectInterval)
	}
}

func collectMetrics1() SystemMetrics {
	metrics := SystemMetrics{
		Timestamp: time.Now().Format("2006-01-02 15:04:05"),
	}
	// collect host info
	metrics.Host = collectHostInfo()
	// Collect CPU metrics
	metrics.CPU = collectCPU1()

	// Collect Memory metrics
	metrics.Memory = collectMemory1()

	// collect Disk metrics
	metrics.Disk = collectDiskMetrics()
	// Collect Network metrics
	metrics.Network = collectNetworkInterfaces1()

	return metrics
}

func collectHostInfo() HostInfo {
	hostInfo := HostInfo{}

	// Get host information
	info, err := host.Info()
	if err != nil {
		fmt.Printf("Error getting host info: %v\n", err)
		return hostInfo
	}
	hostInfo.Hostname = info.Hostname
	hostInfo.HostID = info.HostID
	return hostInfo
}



func collectCPU1() CPUMetrics {
	cpuMetrics := CPUMetrics{}

	// Get total CPU percentage
	percentages, err := cpu.Percent(time.Second, false)
	if err != nil {
		fmt.Printf("Error getting CPU percent: %v\n", err)
		return cpuMetrics
	}

	if len(percentages) > 0 {
		cpuMetrics.TotalUsage = roundToTwo(percentages[0])
	}

	return cpuMetrics
}

func collectMemory1() MemoryMetrics {
	memMetrics := MemoryMetrics{}

	// Virtual memory (RAM) statistics
	vmStat, err := mem.VirtualMemory()
	if err != nil {
		fmt.Printf("Error getting virtual memory: %v\n", err)
		return memMetrics
	}
	
	memMetrics.UsagePercent = roundToTwo(vmStat.UsedPercent)

	return memMetrics
}

func collectDiskMetrics() DiskMetrics {
	diskMetrics := DiskMetrics{}

	// disk partition (C: for Windows, / for Linux)
	var path string
	if os.PathSeparator == '\\' {
		path = "C:\\" // Windows
	} else {
		path = "/" // Linux/Unix
	}

	usage, err := disk.Usage(path)
	if err != nil {
		fmt.Printf("Error getting disk usage for %s: %v\n", path, err)
		return diskMetrics
	}

	diskMetrics.Path = path
	diskMetrics.UsagePercent = roundToTwo(usage.UsedPercent)

	return diskMetrics
}

// roundToTwo rounds a float64 to two decimal places.
func roundToTwo(f float64) float64 {
	return math.Round(f*100) / 100
}

func collectNetworkInterfaces1() []NetworkMetrics {
	var networkMetrics []NetworkMetrics

	// Get network I/O stats per interface
	netIO, err := netutil.IOCounters(true)
	if err != nil {
		fmt.Printf("Error getting network stats: %v\n", err)
		return networkMetrics
	}

	// Get all network interfaces to fetch MAC address
	interfaces, err := net.Interfaces()
	if err != nil {
		fmt.Printf("Error getting network interfaces: %v\n", err)
		return networkMetrics
	}
	// create a map of interface name to MAC address
	macAddress := make(map[string]string)
	for _, iface := range interfaces {
		macAddress[iface.Name] = iface.HardwareAddr.String()
	}
	// combine I/O stats with MAC address

	for _, v := range netIO {
		macAddr := macAddress[v.Name]
		if macAddr == "" {
			macAddr = "N/A"
		}
		netMetric := NetworkMetrics{
			InterfaceName: v.Name,
			BytesSentMB:   v.BytesSent / 1024 / 1024,
			BytesRecvMB:   v.BytesRecv / 1024 / 1024,
			MACAddress:    macAddr,
		}
		networkMetrics = append(networkMetrics, netMetric)
	}

	return networkMetrics
}

func saveToJSON(metrics SystemMetrics, directory string) {
	// Add to current batch
	currentBatch = append(currentBatch, metrics)

	// Check if 30 seconds have passed
	if time.Since(lastFileTime) >= batchInterval {
		writeBatchToFile(directory)
		currentBatch = []SystemMetrics{} // Reset batch
		lastFileTime = time.Now()
	}
}

var (
	currentBatch  []SystemMetrics
	lastFileTime  time.Time
	batchInterval  time.Duration
)

func writeBatchToFile(directory string) {
	if len(currentBatch) == 0 {
		return
	}

	filename := fmt.Sprintf("%s/metrics_%s.json",
		directory,
		time.Now().Format("2006-01-02_15-04-05"))

	data := map[string]interface{}{
		"file_created":  time.Now().Format("2006-01-02 15:04:05"),
		"metrics_count": len(currentBatch),
		"metrics":       currentBatch,
	}

	jsonData, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		fmt.Printf("Error marshaling: %v\n", err)
		return
	}

	err = os.WriteFile(filename, jsonData, 0644)
	if err != nil {
		fmt.Printf("Error writing file: %v\n", err)
		return
	}
	fmt.Printf("Batch file created: %s (%d metrics)\n", filename, len(currentBatch))
}
