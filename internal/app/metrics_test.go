package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMetricsKeepsFullGPUName(t *testing.T) {
	const name = "NVIDIA GeForce RTX 4070 SUPER"
	response := httptest.NewRecorder()
	metricsHandler(name).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/metrics", nil))
	var result hostMetrics
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || result.GPUName != name {
		t.Fatalf("metrics returned %d and GPU name %q, want 200 and %q", response.Code, result.GPUName, name)
	}
}

func TestCPUUsage(t *testing.T) {
	previous, err := parseCPU("cpu 100 0 20 800 80 0 0 0 30 0\ncpu0 1 2 3 4")
	if err != nil || previous.total != 1000 || previous.idle != 880 {
		t.Fatal(previous, err)
	}
	current, err := parseCPU("cpu 150 0 20 830 100 0 0 0 50 0")
	if err != nil || cpuUsage(previous, current) == nil || *cpuUsage(previous, current) != 50 {
		t.Fatal(current, err)
	}
	if cpuUsage(current, previous) != nil || cpuUsage(previous, previous) != nil {
		t.Fatal("invalid counters accepted")
	}
	if _, err := parseCPU("cpu bad 0 0 0"); err == nil {
		t.Fatal("invalid CPU sample accepted")
	}
}
func TestMemoryUsage(t *testing.T) {
	result := memoryUsage("MemTotal: 1000 kB\nMemFree: 50 kB\nMemAvailable: 750 kB\n")
	if result == nil || *result != 25 {
		t.Fatal(result)
	}
	for _, text := range []string{"", "MemTotal: 0 kB", "MemTotal: 100 kB\nMemAvailable: 200 kB", "MemTotal: 100 kB"} {
		if memoryUsage(text) != nil {
			t.Fatal("invalid memory sample accepted", text)
		}
	}
}

func TestParseGPU(t *testing.T) {
	gpu, used, total := parseGPU("42, 2048, 12288\n0, 0, 8192\n")
	if gpu == nil || *gpu != 42 || used == nil || *used != 2048 || total == nil || *total != 12288 {
		t.Fatal(gpu, used, total)
	}
	gpu, used, total = parseGPU("[N/A], 0, 12288")
	if gpu != nil || used == nil || *used != 0 || total == nil {
		t.Fatal("independent metrics lost")
	}
	for _, input := range []string{"", "0", "101, -1, 10", "0, 20, 10", "0, 0, 0", "0, NaN, 10"} {
		_, used, total = parseGPU(input)
		if used != nil || total != nil {
			t.Fatalf("invalid VRAM accepted: %s", input)
		}
	}
}

func TestNetworkMetrics(t *testing.T) {
	devices := "Inter-| Receive | Transmit\nlo: 999 0 0 0 0 0 0 0 999 0 0 0 0 0 0 0\ndocker0: 999 0 0 0 0 0 0 0 999 0 0 0 0 0 0 0\neth0: 1000 0 0 0 0 0 0 0 3000 0 0 0 0 0 0 0\nwlan0: 9000 0 0 0 0 0 0 0 8000 0 0 0 0 0 0 0"
	routes := "Iface Destination Gateway Flags RefCnt Use Metric Mask\nwlan0 00000000 01000000 0003 0 0 600 00000000\neth0 00000000 01000000 0003 0 0 100 00000000\ndocker0 000011AC 00000000 0001 0 0 0 0000FFFF"
	sample, err := parseNetwork(devices, routes)
	if err != nil || sample.name != "eth0" || sample.received != 1000 || sample.sent != 3000 {
		t.Fatal(sample, err)
	}
	down, up := networkRates(sample, networkSample{"eth0", 6000, 13000}, 5*time.Second)
	if down == nil || up == nil || *down != 1000 || *up != 2000 {
		t.Fatal(down, up)
	}
	for _, current := range []networkSample{{"eth1", 6000, 13000}, {"eth0", 1, 13000}, {"eth0", 6000, 1}} {
		if d, u := networkRates(sample, current, time.Second); d != nil || u != nil {
			t.Fatal("reset/interface change accepted")
		}
	}
	if d, u := networkRates(sample, sample, 0); d != nil || u != nil {
		t.Fatal("zero interval accepted")
	}
	if d, u := networkRates(sample, sample, time.Second); d == nil || u == nil || *d != 0 || *u != 0 {
		t.Fatal("idle network invalid")
	}
	for _, dev := range []string{"", "eth0: bad 0 0 0 0 0 0 0 3000 0 0 0 0 0 0 0", "eth0: 100 200"} {
		if _, err := parseNetwork(dev, routes); err == nil {
			t.Fatal("invalid counters accepted")
		}
	}
	if _, err := parseNetwork(devices, ""); err == nil {
		t.Fatal("missing default accepted")
	}
}
