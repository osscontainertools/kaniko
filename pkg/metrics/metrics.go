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

// Package metrics totals the per-file work of a build that is too fine for a
// span of its own: walking and hashing the filesystem, writing the layer tar,
// extracting. Telemetry turns it on and reads the totals back as span
// attributes. Off, every hook is a single atomic load.
//
// Per-file hooks add to atomic counters and never start a timer, so the cost
// stays flat however many files a snapshot walks.
//
// The package imports only the standard library, so every other package can
// hook into it without an import cycle.
package metrics

import (
	"sync/atomic"
	"time"
)

var enabled atomic.Bool

// Enable turns collection on. Telemetry calls it once, before the build.
func Enable() {
	enabled.Store(true)
}

// Enabled reports whether counters are being collected.
func Enabled() bool {
	return enabled.Load()
}

// Now returns the current time, or the zero time when metrics are off so that
// the matching Since does nothing.
func Now() time.Time {
	if !enabled.Load() {
		return time.Time{}
	}
	return time.Now()
}

// Stat totals one phase: how often it ran, for how long in sum, and the bytes
// and items it handled. items names what an item is in the attribute key.
// Every field is atomic, so goroutines can share a Stat.
type Stat struct {
	name    string
	items   string
	count   atomic.Int64
	totalNs atomic.Int64
	bytes   atomic.Int64
	itemsN  atomic.Int64
}

var stats []*Stat

func newStat(name, items string) *Stat {
	s := &Stat{name: name, items: items}
	stats = append(stats, s)
	return s
}

// Since records one run that began at start. A zero start, from Now with
// metrics off, records nothing.
func (s *Stat) Since(start time.Time) {
	s.Observe(start, 0, 0)
}

// Observe records one run that began at start, with the bytes and items it handled.
func (s *Stat) Observe(start time.Time, bytes, items int64) {
	if start.IsZero() {
		return
	}
	s.count.Add(1)
	s.totalNs.Add(int64(time.Since(start)))
	s.add(bytes, items)
}

// Add counts bytes and items without a timing. It is meant for per-file hooks,
// which must stay a couple of atomic adds.
func (s *Stat) Add(bytes, items int64) {
	if !enabled.Load() {
		return
	}
	s.add(bytes, items)
}

func (s *Stat) add(bytes, items int64) {
	if bytes != 0 {
		s.bytes.Add(bytes)
	}
	if items != 0 {
		s.itemsN.Add(items)
	}
}

// Totals is every Stat read out at one moment.
type Totals []totals

type totals struct {
	count, totalNs, bytes, items int64
}

// Load reads every Stat.
func Load() Totals {
	out := make(Totals, len(stats))
	for i, s := range stats {
		out[i] = totals{s.count.Load(), s.totalNs.Load(), s.bytes.Load(), s.itemsN.Load()}
	}
	return out
}

// Attributes returns what each Stat gained since base, keyed as
// <name>.count, <name>.ms, <name>.bytes and <name>.<items>. Zero values are
// left out. A nil base gives the totals of the whole run.
func (base Totals) Attributes() map[string]int64 {
	out := map[string]int64{}
	now := Load()
	for i, s := range stats {
		d := now[i]
		if base != nil {
			d.count -= base[i].count
			d.totalNs -= base[i].totalNs
			d.bytes -= base[i].bytes
			d.items -= base[i].items
		}
		if d.count != 0 {
			out[s.name+".count"] = d.count
			out[s.name+".ms"] = time.Duration(d.totalNs).Milliseconds()
		}
		if d.bytes != 0 {
			out[s.name+".bytes"] = d.bytes
		}
		if d.items != 0 && s.items != "" {
			out[s.name+"."+s.items] = d.items
		}
	}
	return out
}
