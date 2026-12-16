// sampler.go provides lightweight host/process utilisation sampling used to
// feed cpu_utilization and memory_utilization metrics from every instrumented
// application service. Samples are rate-limited per service so they cannot
// flood the telemetry pipeline.
package otel

import (
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	sampleInterval    = 30 * time.Second
	meminfoCacheEvery = 60 * time.Second
	clockTicksPerSec  = 100.0 // Linux USER_HZ
)

type utilSampler struct {
	mu           sync.Mutex
	lastAt       time.Time
	lastProcTicks float64
	memAt        time.Time
	memTotalKB   float64
	memAvailKB   float64
}

var samplers sync.Map // service name -> *utilSampler

// sampleUtilization returns process CPU percentage (0-100, averaged over the
// sampling interval) and node memory usage percentage for the given service.
// It reports ok=false when called again too soon, rate-limiting the metric.
func sampleUtilization(service string) (cpuPct, memPct float64, ok bool) {
	any, _ := samplers.LoadOrStore(service, &utilSampler{})
	s := any.(*utilSampler)

	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	if !s.lastAt.IsZero() && now.Sub(s.lastAt) < sampleInterval {
		return 0, 0, false
	}

	cpuPct = 0
	if ticks, err := procCPUTicks(); err == nil {
		if !s.lastAt.IsZero() {
			elapsed := now.Sub(s.lastAt).Seconds()
			if elapsed > 0 && runtime.NumCPU() > 0 {
				coreFraction := ((ticks - s.lastProcTicks) / clockTicksPerSec) / elapsed
				cpuPct = clamp01(coreFraction/float64(runtime.NumCPU())) * 100
			}
		}
		s.lastProcTicks = ticks
	}
	s.lastAt = now

	memPct = 0
	if now.Sub(s.memAt) > meminfoCacheEvery || s.memTotalKB == 0 {
		if total, avail, err := memInfo(); err == nil {
			s.memTotalKB, s.memAvailKB = total, avail
			s.memAt = now
		}
	}
	if s.memTotalKB > 0 && s.memAvailKB >= 0 {
		memPct = clamp01((s.memTotalKB-s.memAvailKB)/s.memTotalKB) * 100
	}
	return cpuPct, memPct, true
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// procCPUTicks returns utime+stime for this process in clock ticks.
func procCPUTicks() (float64, error) {
	data, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return 0, err
	}
	// Fields after the last ')' are state(3), ppid(4), ... utime(14), stime(15).
	end := strings.LastIndex(string(data), ")")
	if end < 0 {
		return 0, os.ErrInvalid
	}
	fields := strings.Fields(string(data)[end+1:])
	if len(fields) < 13 {
		return 0, os.ErrInvalid
	}
	utime, err1 := strconv.ParseFloat(fields[11], 64)
	stime, err2 := strconv.ParseFloat(fields[12], 64)
	if err1 != nil || err2 != nil {
		return 0, os.ErrInvalid
	}
	return utime + stime, nil
}

// memInfo returns MemTotal and MemAvailable in kB from /proc/meminfo.
func memInfo() (float64, float64, error) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0, err
	}
	var total, avail float64
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.Fields(line)
		if len(parts) < 2 {
			continue
		}
		switch parts[0] {
		case "MemTotal:":
			total, _ = strconv.ParseFloat(parts[1], 64)
		case "MemAvailable:":
			avail, _ = strconv.ParseFloat(parts[1], 64)
		}
	}
	if total == 0 {
		return 0, 0, os.ErrInvalid
	}
	return total, avail, nil
}
