package systeminfo

// EverHub: the CPU load between two reads of /proc/stat, for GetCpuUtilization. Several callers (pages, LCD, devices)
// share the counters of the last read. Its counters move once per kernel tick: two reads within one tick have no time
// between them, upstream's 0/0 was NaN, which json.Marshal refuses.
// License: GPL-3.0 or later

import "sync"

var (
	cpuShareLock sync.Mutex
	lastCpuShare float64
)

// cpuShare returns the busy share in percent since the previous call; without time in between the last value
func cpuShare(total, idle int) float64 {
	cpuShareLock.Lock()
	defer cpuShareLock.Unlock()

	totalDiff, idleDiff := total-prevTotal, idle-prevIdle
	if totalDiff <= 0 {
		return lastCpuShare
	}
	prevTotal, prevIdle = total, idle
	// iowait may go down between two reads (proc(5)), so the share is kept within 0-100
	lastCpuShare = min(max(float64(totalDiff-idleDiff)/float64(totalDiff)*100, 0), 100)
	return lastCpuShare
}
