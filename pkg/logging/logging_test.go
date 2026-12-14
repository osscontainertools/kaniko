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

package logging

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
)

func TestLogsRedactTokens(t *testing.T) {
	// The prefix is split off so the repository never holds a complete token.
	random := "3ClSkgLv3iyNGctYU0i1vLfUVXDahWURXvZS"
	token := "ghp" + "_" + random

	logger := logrus.StandardLogger()
	oldOutput := logger.Out
	t.Cleanup(func() { logger.SetOutput(oldOutput) })
	var out bytes.Buffer
	logger.SetOutput(&out)

	logrus.WithError(errors.New("auth "+token)).WithField("arg", "TOKEN="+token).Infof("ARG TOKEN=%s", token)

	if strings.Contains(out.String(), random) {
		t.Fatalf("token reached the log: %s", out.String())
	}
}
