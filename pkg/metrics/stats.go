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

// The phases that have no span of their own. Documented in docs/telemetry.md.
var (
	CacheKey        = newStat("cache.key", "")           // populateCompositeKey, hashes COPY sources
	CacheKeyHash    = newStat("cache.key_hash", "files") // no timing; bytes: context file content hashed
	CacheLookupHit  = newStat("cache.lookup_hit", "")    // a cache lookup that found a layer
	CacheLookupMiss = newStat("cache.lookup_miss", "")   // a cache lookup that found none

	SnapshotScanFull = newStat("snapshot.scan_full", "paths") // scanFullFilesystem; changed paths before resolving
	SnapshotSyncfs   = newStat("snapshot.syncfs", "")         // syncfs before a full scan
	SnapshotWalk     = newStat("snapshot.walk", "paths")      // one WalkFS; paths visited. Includes hashing when the walk checks for changes
	SnapshotWalkStat = newStat("snapshot.walk_stat", "paths") // one GetFSInfoMap (--use-new-run); paths visited
	SnapshotHash     = newStat("snapshot.hash", "files")      // no timing; bytes: file content hashed
	SnapshotResolve  = newStat("snapshot.resolve", "")        // resolving paths, ignore list and layered map updates
	SnapshotAdd      = newStat("snapshot.add", "files")       // adding the listed files of a command, hashing them
	SnapshotTar      = newStat("snapshot.tar", "entries")     // writing the layer tar; entries without whiteouts

	LayerExtract = newStat("layer.extract", "entries") // one layer into a directory; bytes: tar content
)
