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

package executor

import (
	"maps"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/dockerfile"
	"github.com/osscontainertools/kaniko/pkg/util"
)

// offsetStages rewrites the references in the instructions in place.
func offsetStages(stages []config.KanikoStage, job int, offset int) []config.KanikoStage {
	shift := func(from string) string {
		index, err := strconv.Atoi(from)
		if err != nil {
			return from
		}
		return strconv.Itoa(index + offset)
	}
	shifted := slices.Clone(stages)
	for i := range shifted {
		s := &shifted[i]
		s.Job = job
		s.Index += offset
		if s.BaseImageStoredLocally {
			s.BaseImageIndex += offset
		}
		for _, cmd := range s.Commands {
			switch c := cmd.(type) {
			case *instructions.CopyCommand:
				c.From = shift(c.From)
			case *instructions.RunCommand:
				for _, m := range dockerfile.CrossStageMounts(c) {
					m.From = shift(m.From)
				}
			}
		}
	}
	return shifted
}

func stagesOfJob(stages []config.KanikoStage, job int) []config.KanikoStage {
	var own []config.KanikoStage
	for _, s := range stages {
		if s.Job == job {
			own = append(own, s)
		}
	}
	return own
}

func endsEarlierJob(stages []config.KanikoStage, i int) bool {
	return i+1 < len(stages) && stages[i+1].Job != stages[i].Job
}

func storedLayerPath(job int, cacheKey string) string {
	if job > 0 {
		cacheKey = strconv.Itoa(job) + "-" + cacheKey
	}
	return filepath.Join(config.KanikoLayersDir, cacheKey)
}

func calculateJobDependencies(stages []config.KanikoStage, jobs []*config.KanikoOptions, fileContexts []util.FileContext, cacheInfo []*stageCacheInfo) (map[int][]string, map[int][]string, map[*instructions.CopyCommand][]string, error) {
	crossStage := map[int][]string{}
	mount := map[int][]string{}
	copySources := map[*instructions.CopyCommand][]string{}
	for job, opts := range jobs {
		jobCrossStage, jobMount, jobCopySources, _, err := CalculateDependencies(stagesOfJob(stages, job), opts, fileContexts[job], cacheInfo)
		if err != nil {
			return nil, nil, nil, err
		}
		maps.Copy(crossStage, jobCrossStage)
		maps.Copy(mount, jobMount)
		maps.Copy(copySources, jobCopySources)
	}
	return crossStage, mount, copySources, nil
}
