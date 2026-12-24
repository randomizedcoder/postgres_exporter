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

package config

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func captureWarnLogger() (*bytes.Buffer, *slog.Logger) {
	var buf bytes.Buffer
	return &buf, slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))
}

func TestWarnIfWorldReadable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secret")
	const fileContents = "contents-that-must-not-be-logged"

	if err := os.WriteFile(path, []byte(fileContents), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("owner only", func(t *testing.T) {
		buf, logger := captureWarnLogger()
		WarnIfWorldReadable(path, logger)
		if buf.Len() != 0 {
			t.Fatalf("unexpected warning: %s", buf.String())
		}
	})

	for _, mode := range []os.FileMode{0o640, 0o644, 0o604, 0o601, 0o666} {
		t.Run(mode.String(), func(t *testing.T) {
			if err := os.Chmod(path, mode); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(path, 0o600) })

			buf, logger := captureWarnLogger()
			WarnIfWorldReadable(path, logger)
			got := buf.String()
			if !strings.Contains(got, "level=WARN") || !strings.Contains(got, path) {
				t.Fatalf("missing permission warning: %s", got)
			}
			if strings.Contains(got, fileContents) {
				t.Fatalf("warning echoes file contents: %s", got)
			}
		})
	}

	t.Run("missing file", func(t *testing.T) {
		buf, logger := captureWarnLogger()
		WarnIfWorldReadable(filepath.Join(dir, "missing"), logger)
		if buf.Len() != 0 {
			t.Fatalf("unexpected warning: %s", buf.String())
		}
	})

	t.Run("nil logger", func(t *testing.T) {
		WarnIfWorldReadable(path, nil) // must not panic
	})
}
