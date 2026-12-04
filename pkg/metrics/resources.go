/*
Copyright 2026 OSS Container Tools

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package metrics

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const cgroupRoot = "/sys/fs/cgroup"

// Resources reads what kaniko and its children used so far, and the counters
// of the cgroup v2 it runs in where one is mounted. Best effort: what cannot
// be read is left out.
func Resources() map[string]int64 {
	out := map[string]int64{}
	for prefix, who := range map[string]int{"process": syscall.RUSAGE_SELF, "children": syscall.RUSAGE_CHILDREN} {
		var ru syscall.Rusage
		if syscall.Getrusage(who, &ru) != nil {
			continue
		}
		out[prefix+".cpu.user_ms"] = time.Duration(ru.Utime.Nano()).Milliseconds()
		out[prefix+".cpu.sys_ms"] = time.Duration(ru.Stime.Nano()).Milliseconds()
		// kilobytes on Linux
		out[prefix+".maxrss_kb"] = ru.Maxrss
	}
	dir := cgroupDir()
	if dir == "" {
		return out
	}
	peak, err := readCgroupValue(filepath.Join(dir, "memory.peak"))
	if err == nil {
		out["cgroup.memory.peak_bytes"] = peak
	}
	events := readCgroupKeyed(filepath.Join(dir, "memory.events"))
	for _, key := range []string{"oom", "oom_kill"} {
		v, ok := events[key]
		if ok {
			out["cgroup.memory."+key] = v
		}
	}
	cpu := readCgroupKeyed(filepath.Join(dir, "cpu.stat"))
	v, ok := cpu["nr_throttled"]
	if ok {
		out["cgroup.cpu.nr_throttled"] = v
	}
	v, ok = cpu["throttled_usec"]
	if ok {
		out["cgroup.cpu.throttled_ms"] = v / 1000
	}
	return out
}

// cgroupDir finds this process's cgroup v2 directory: the path from
// /proc/self/cgroup when the whole hierarchy is mounted, else the mount root,
// which is the container's own cgroup under a cgroup namespace.
func cgroupDir() string {
	var candidates []string
	data, err := os.ReadFile("/proc/self/cgroup")
	if err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			p, ok := strings.CutPrefix(line, "0::")
			if ok && p != "/" && p != "" {
				candidates = append(candidates, filepath.Join(cgroupRoot, p))
			}
		}
	}
	candidates = append(candidates, cgroupRoot)
	for _, c := range candidates {
		// the root cgroup has no memory.current
		_, err := os.Stat(filepath.Join(c, "memory.current"))
		if err == nil {
			return c
		}
	}
	return ""
}

func readCgroupValue(path string) (int64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
}

// readCgroupKeyed parses a flat keyed file, "key value" per line.
func readCgroupKeyed(path string) map[string]int64 {
	out := map[string]int64{}
	data, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		n, err := strconv.ParseInt(f[1], 10, 64)
		if err == nil {
			out[f[0]] = n
		}
	}
	return out
}
