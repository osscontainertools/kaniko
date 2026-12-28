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
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/moby/sys/user"
	"github.com/osscontainertools/kaniko/pkg/hint"
	"github.com/osscontainertools/kaniko/pkg/util"
)

func reportAccountHints(rootDir, userSpec string) {
	userName, groupName, _ := strings.Cut(userSpec, ":")
	passwdPath := filepath.Join(rootDir, "etc/passwd")
	_, err := strconv.Atoi(userName)
	if userName != "" && errors.Is(err, strconv.ErrSyntax) && !util.CheckIgnoreList(passwdPath) {
		users, err := user.ParsePasswdFileFilter(passwdPath, func(u user.User) bool { return u.Name == userName })
		if len(users) == 0 && (err == nil || os.IsNotExist(err)) {
			hint.Report(hint.UserUnknown, "user %q is not in the final /etc/passwd, create it in the image or use a numeric UID", userName)
		}
	}
	groupPath := filepath.Join(rootDir, "etc/group")
	_, err = strconv.Atoi(groupName)
	if groupName != "" && errors.Is(err, strconv.ErrSyntax) && !util.CheckIgnoreList(groupPath) {
		groups, err := user.ParseGroupFileFilter(groupPath, func(g user.Group) bool { return g.Name == groupName })
		if len(groups) == 0 && (err == nil || os.IsNotExist(err)) {
			hint.Report(hint.GroupUnknown, "group %q is not in the final /etc/group, create it in the image or use a numeric GID", groupName)
		}
	}
}
