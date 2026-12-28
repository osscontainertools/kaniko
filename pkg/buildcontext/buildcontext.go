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

package buildcontext

import (
	"errors"
	"strings"

	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/constants"
	"github.com/osscontainertools/kaniko/pkg/util"
)

const (
	TarBuildContextPrefix = "tar://"
)

var (
	newGCS       func(context string) BuildContext
	newS3        func(context string) BuildContext
	newGit       func(context string, opts BuildOptions) BuildContext
	newAzureBlob func(context string) BuildContext
)

type BuildOptions struct {
	GitBranch            string
	GitSingleBranch      bool
	GitDepth             int
	GitRecurseSubmodules bool
	InsecureSkipTLS      bool
}

// BuildContext unifies calls to download and unpack the build context.
type BuildContext interface {
	// Unpacks a build context and returns the directory where it resides
	UnpackTarFromBuildContext() (string, error)
}

// GetBuildContext parses srcContext for the prefix and returns related buildcontext
// parser
func GetBuildContext(srcContext string, opts BuildOptions) (BuildContext, error) {
	if !strings.Contains(srcContext, "://") {
		return &Dir{context: srcContext}, nil
	}
	split := strings.SplitAfter(srcContext, "://")
	if len(split) > 1 {
		prefix := split[0]
		context := split[1]

		switch prefix {
		case constants.GCSBuildContextPrefix:
			if newGCS == nil {
				return nil, config.NotCompiled("the gs:// build context")
			}
			return newGCS(srcContext), nil
		case constants.S3BuildContextPrefix:
			if newS3 == nil {
				return nil, config.NotCompiled("the s3:// build context")
			}
			return newS3(srcContext), nil
		case constants.LocalDirBuildContextPrefix:
			return &Dir{context: context}, nil
		case constants.GitBuildContextPrefix:
			if newGit == nil {
				return nil, config.NotCompiled("the git:// build context")
			}
			return newGit(context, opts), nil
		case constants.HTTPSBuildContextPrefix:
			if util.ValidAzureBlobStorageHost(srcContext) {
				if newAzureBlob == nil {
					return nil, config.NotCompiled("the Azure Blob Storage build context")
				}
				return newAzureBlob(srcContext), nil
			}
			return &HTTPSTar{context: srcContext}, nil
		case TarBuildContextPrefix:
			return &Tar{context: context}, nil
		}
	}
	return nil, errors.New("unknown build context prefix provided, please use one of the following: gs://, dir://, tar://, s3://, git://, https://")
}
