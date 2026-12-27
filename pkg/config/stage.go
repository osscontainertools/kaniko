/*
Copyright 2018 Google LLC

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

package config

import (
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
)

type SaveStage int

const (
	SaveStageNone SaveStage = iota
	SaveStageDisk
	SaveStageRootFS
)

// KanikoStage wraps a stage of the Dockerfile and provides extra information
type KanikoStage struct {
	Name                   string
	BaseName               string
	Commands               []instructions.Command
	BaseImageIndex         int
	BaseImageDigest        string
	BaseEnv                []string
	Push                   bool
	Final                  bool
	BaseImageStoredLocally bool
	SaveStage              SaveStage
	MetaArgs               []instructions.ArgCommand
	Index                  int
	Platform               string
	Reset                  []string
	Unpack                 bool
	BakeTarget             int
	InheritFS              bool
	KeepFS                 bool
	DeferSnapshot          bool // the child snapshots the changes of this stage
}
