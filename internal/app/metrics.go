package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type hostMetrics struct {
	NetworkDownload  *float64 `json:"networkDownloadBps"`
	NetworkUpload    *float64 `json:"networkUploadBps"`
	NetworkInterface string   `json:"networkInterface,omitempty"`
	VRAMUsedMiB      *float64 `json:"vramUsedMiB"`
	VRAMTotalMiB     *float64 `json:"vramTotalMiB"`
	CPU              *float64 `json:"cpu"`
	GPU              *float64 `json:"gpu"`
	GPUName          string   `json:"gpuName,omitempty"`
	RAM              *float64 `json:"ram"`
	Disk             *float64 `json:"disk"`
}

type cpuSample struct{ total, idle uint64 }

func parseCPU(text string) (cpuSample, error) {
	fields := strings.Fields(strings.SplitN(text, "\n", 2)[0])
	if len(fields) < 5 || fields[0] != "cpu" {
		return cpuSample{}, fmt.Errorf("invalid cpu sample")
	}
	var sample cpuSample
	// Guest time is already included in user and nice time.
	for i, field := range fields[1:] {
		if i >= 8 {
			break
		}
		value, err := strconv.ParseUint(field, 10, 64)
		if err != nil {
			return cpuSample{}, err
		}
		sample.total += value
		if i == 3 || i == 4 {
			sample.idle += value
		}
	}
	return sample, nil
}
func cpuUsage(previous, current cpuSample) *float64 {
	if current.total <= previous.total || current.idle < previous.idle {
		return nil
	}
	total, idle := current.total-previous.total, current.idle-previous.idle
	if idle > total {
		return nil
	}
	value := float64(total-idle) / float64(total) * 100
	return &value
}
func memoryUsage(text string) *float64 {
	var total, available float64
	found := false
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		value, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			total = value
		case "MemAvailable:":
			available = value
			found = true
		}
	}
	if !found || total <= 0 || available < 0 || available > total {
		return nil
	}
	value := (total - available) / total * 100
	return &value
}
func parseGPU(text string) (gpu, used, total *float64) {
	fields := strings.Split(strings.SplitN(strings.TrimSpace(text), "\n", 2)[0], ",")
	if len(fields) != 3 {
		return
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(fields[0]), 64); err == nil && v >= 0 && v <= 100 {
		gpu = &v
	}
	u, e1 := strconv.ParseFloat(strings.TrimSpace(fields[1]), 64)
	t, e2 := strconv.ParseFloat(strings.TrimSpace(fields[2]), 64)
	if e1 == nil && e2 == nil && t > 0 && u >= 0 && u <= t {
		used = &u
		total = &t
	}
	return
}

type networkSample struct {
	name           string
	received, sent uint64
}

func parseNetwork(devices, routes string) (networkSample, error) {
	name := ""
	var metric uint64
	for _, line := range strings.Split(routes, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 8 || fields[1] != "00000000" || fields[7] != "00000000" {
			continue
		}
		flags, e1 := strconv.ParseUint(fields[3], 16, 64)
		current, e2 := strconv.ParseUint(fields[6], 10, 64)
		if e1 != nil || e2 != nil || flags&1 == 0 || fields[0] == "lo" {
			continue
		}
		if name == "" || current < metric {
			name = fields[0]
			metric = current
		}
	}
	if name == "" {
		return networkSample{}, fmt.Errorf("default network interface unavailable")
	}
	for _, line := range strings.Split(devices, "\n") {
		device, counters, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(device) != name {
			continue
		}
		fields := strings.Fields(counters)
		if len(fields) != 16 {
			break
		}
		received, e1 := strconv.ParseUint(fields[0], 10, 64)
		sent, e2 := strconv.ParseUint(fields[8], 10, 64)
		if e1 == nil && e2 == nil {
			return networkSample{name, received, sent}, nil
		}
		break
	}
	return networkSample{}, fmt.Errorf("network counters unavailable")
}
func networkRates(previous, current networkSample, elapsed time.Duration) (download, upload *float64) {
	if previous.name == "" || previous.name != current.name || elapsed <= 0 || current.received < previous.received || current.sent < previous.sent {
		return nil, nil
	}
	rx := float64(current.received-previous.received) / elapsed.Seconds()
	tx := float64(current.sent-previous.sent) / elapsed.Seconds()
	return &rx, &tx
}

func metricsHandler(gpuName string) http.HandlerFunc {
	var mu sync.Mutex
	var checked time.Time
	var previous cpuSample
	var previousNetwork networkSample
	var networkAt time.Time
	if data, err := os.ReadFile("/host/stat"); err == nil {
		previous, _ = parseCPU(string(data))
	}
	var cached hostMetrics
	return func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if time.Since(checked) > 5*time.Second {
			next := hostMetrics{GPUName: gpuName}
			sampled := time.Now()
			devices, devErr := os.ReadFile("/host/netdev")
			routes, routeErr := os.ReadFile("/host/netroute")
			if devErr == nil && routeErr == nil {
				if current, err := parseNetwork(string(devices), string(routes)); err == nil {
					next.NetworkInterface = current.name
					if !networkAt.IsZero() {
						next.NetworkDownload, next.NetworkUpload = networkRates(previousNetwork, current, sampled.Sub(networkAt))
					}
					previousNetwork = current
					networkAt = sampled
				} else {
					previousNetwork = networkSample{}
					networkAt = time.Time{}
				}
			} else {
				previousNetwork = networkSample{}
				networkAt = time.Time{}
			}
			if data, err := os.ReadFile("/host/stat"); err == nil {
				if current, err := parseCPU(string(data)); err == nil {
					if previous.total > 0 {
						next.CPU = cpuUsage(previous, current)
					}
					previous = current
				}
			}
			if data, err := os.ReadFile("/host/meminfo"); err == nil {
				next.RAM = memoryUsage(string(data))
			}
			var disk syscall.Statfs_t
			if syscall.Statfs("/host/disk", &disk) == nil && disk.Blocks >= disk.Bfree {
				used := disk.Blocks - disk.Bfree
				if total := used + disk.Bavail; total > 0 {
					v := float64(used) / float64(total) * 100
					next.Disk = &v
				}
			}
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			data, err := exec.CommandContext(ctx, "nvidia-smi", "--query-gpu=utilization.gpu,memory.used,memory.total", "--format=csv,noheader,nounits").Output()
			cancel()
			if err == nil {
				// This server has one GPU; use the first result.
				next.GPU, next.VRAMUsedMiB, next.VRAMTotalMiB = parseGPU(string(data))
			}
			cached = next
			checked = time.Now()
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if err := json.NewEncoder(w).Encode(cached); err != nil {
			return
		}
	}
}
