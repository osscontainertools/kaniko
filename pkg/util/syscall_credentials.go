/*
Copyright 2020 Google LLC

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

package util

import (
	"fmt"
	"strconv"
	"strings"
	"syscall"

	"github.com/osscontainertools/kaniko/pkg/config"
	"github.com/sirupsen/logrus"
)

func SyscallCredentials(userStr string) (*syscall.Credential, error) {
	uid, gid, err := getUIDAndGIDFromString(userStr)
	if err != nil {
		return nil, fmt.Errorf("get uid/gid: %w", err)
	}

	u, err := LookupUser(strconv.FormatUint(uint64(uid), 10))
	if err != nil {
		return nil, fmt.Errorf("lookup: %w", err)
	}
	logrus.Infof("Util.Lookup returned: %+v", u)

	// initiliaze empty
	groups := []uint32{}

	gidStr, err := groupIDs(u)
	if err != nil {
		return nil, fmt.Errorf("group ids for user: %w", err)
	}

	for _, g := range gidStr {
		i, err := strconv.ParseUint(g, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("parseuint: %w", err)
		}

		groups = append(groups, uint32(i))
	}

	if config.FF.UserDefaultRootGroup {
		_, groupStr, _ := strings.Cut(userStr, ":")
		if groupStr == "" {
			if u.Gid == "" {
				gid = 0
			} else {
				parsedGID, err := getGID(u.Gid)
				if err != nil {
					return nil, fmt.Errorf("parsing primary gid %q: %w", u.Gid, err)
				}
				gid = parsedGID
			}
		}
	} else if !strings.Contains(userStr, ":") {
		if u.Gid != "" {
			gid, _ = getGID(u.Gid)
		}
	}

	return &syscall.Credential{
		Uid:    uid,
		Gid:    gid,
		Groups: groups,
	}, nil
}
