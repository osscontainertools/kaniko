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

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/osscontainertools/kaniko/cmd/executor/cmd"
	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/osscontainertools/kaniko/pkg/creds"
	"github.com/osscontainertools/kaniko/pkg/seccomp"
	"github.com/osscontainertools/kaniko/pkg/util"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == seccomp.RunnerArg {
		err := seccomp.RunAndExecFromArgs()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	helper, ok := creds.Helpers[filepath.Base(os.Args[0])]
	if ok {
		os.Exit(helper())
	}
	if config.FF.NativeInit && os.Getpid() == 1 {
		code, err := util.RunAsInit()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(code)
	}

	util.LoadSystemCertPool()
	if err := cmd.RootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
