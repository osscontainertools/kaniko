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
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/moby/sys/user"
	"github.com/osscontainertools/kaniko/pkg/hint"
	"github.com/osscontainertools/kaniko/pkg/util"
	"github.com/sirupsen/logrus"
)

func openAccountFile(path string) (fs.File, error) {
	// Opening a fifo blocks.
	fi, err := fs.Stat(util.FSys, path)
	if err != nil {
		return nil, err
	}
	// The limit of the parser's own path-based functions.
	if !fi.Mode().IsRegular() || fi.Size() > 10<<20 {
		return nil, fmt.Errorf("%s is not a regular file of at most 10 MiB", path)
	}
	return util.FSys.Open(path)
}

func reportAccountHints(rootDir, userSpec string) {
	userName, groupName, _ := strings.Cut(userSpec, ":")
	passwdPath := filepath.Join(rootDir, "etc/passwd")
	_, err := strconv.Atoi(userName)
	if userName != "" && errors.Is(err, strconv.ErrSyntax) && !util.CheckIgnoreList(passwdPath) {
		var users []user.User
		f, err := openAccountFile(passwdPath)
		if err == nil {
			users, err = user.ParsePasswdFilter(f, func(u user.User) bool { return u.Name == userName })
			closeErr := f.Close()
			if closeErr != nil {
				logrus.Debugf("Closing %s for hints: %v", passwdPath, closeErr)
			}
		}
		if err != nil && !os.IsNotExist(err) {
			logrus.Debugf("Reading %s for hints: %v", passwdPath, err)
		} else if len(users) == 0 {
			hint.Report(hint.UserUnknown, "user %q is not in the final /etc/passwd, create it in the image or use a numeric UID", userName)
		}
	}
	groupPath := filepath.Join(rootDir, "etc/group")
	_, err = strconv.Atoi(groupName)
	if groupName != "" && errors.Is(err, strconv.ErrSyntax) && !util.CheckIgnoreList(groupPath) {
		var groups []user.Group
		f, err := openAccountFile(groupPath)
		if err == nil {
			groups, err = user.ParseGroupFilter(f, func(g user.Group) bool { return g.Name == groupName })
			closeErr := f.Close()
			if closeErr != nil {
				logrus.Debugf("Closing %s for hints: %v", groupPath, closeErr)
			}
		}
		if err != nil && !os.IsNotExist(err) {
			logrus.Debugf("Reading %s for hints: %v", groupPath, err)
		} else if len(groups) == 0 {
			hint.Report(hint.GroupUnknown, "group %q is not in the final /etc/group, create it in the image or use a numeric GID", groupName)
		}
	}
}
