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
	"net/http"
	"net/http/httptest"
	"testing"
)

// Profiling must be off by default: /debug/pprof/cmdline discloses the
// process command line, and the profile endpoints enable CPU burn.
func TestPprofHandlerDisabledByDefault(t *testing.T) {
	if got := pprofHandler(false); got != nil {
		t.Fatalf("pprofHandler(false) = %v, want nil", got)
	}
}

func TestPprofHandlerServesStandardEndpoints(t *testing.T) {
	handler := pprofHandler(true)
	if handler == nil {
		t.Fatal("pprofHandler(true) = nil, want handler")
	}

	// /debug/pprof/profile and /debug/pprof/trace run profiling for a
	// duration, so only the instant endpoints are exercised here.
	for _, path := range []string{"/debug/pprof/", "/debug/pprof/cmdline", "/debug/pprof/symbol"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: status = %d, want %d", path, rec.Code, http.StatusOK)
			}
		})
	}
}
