// Copyright The Prometheus Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"bytes"
	"log/slog"
	"os"
	"strings"
	"testing"
)

func TestGetDataSourcesWarnsOnWorldReadableSecretFiles(t *testing.T) {
	clearDataSourceEnv(t)

	oldLogger := logger
	t.Cleanup(func() { logger = oldLogger })

	userFile := writeSecretFile(t, "user", testUser)
	if err := os.Chmod(userFile, 0o644); err != nil {
		t.Fatal(err)
	}
	passFile := writeSecretFile(t, "pass", testPass) // 0600, must not warn

	t.Setenv("DATA_SOURCE_USER_FILE", userFile)
	t.Setenv("DATA_SOURCE_PASS_FILE", passFile)
	t.Setenv("DATA_SOURCE_URI", "localhost:5432/?sslmode=disable")

	var buf bytes.Buffer
	logger = slog.New(slog.NewTextHandler(&buf, nil))

	if _, err := getDataSources(dataSourceOpts{}); err != nil {
		t.Fatalf("getDataSources() error = %v", err)
	}

	got := buf.String()
	if !strings.Contains(got, "level=WARN") || !strings.Contains(got, userFile) {
		t.Fatalf("missing permission warning for user file: %s", got)
	}
	if strings.Contains(got, passFile) {
		t.Fatalf("unexpected warning for 0600 pass file: %s", got)
	}
	if strings.Contains(got, testUser) || strings.Contains(got, testPass) {
		t.Fatalf("warning echoes secret contents: %s", got)
	}
}
