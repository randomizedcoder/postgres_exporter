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

package exporter

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/blang/semver/v4"
	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/promslog"
)

// TestQueryNamespaceMappingColumnConversion runs a value through a custom query
// the way a scrape does, from the YAML definition to the exported gauge.
func TestQueryNamespaceMappingColumnConversion(t *testing.T) {
	tests := []struct {
		description   string
		usage         string
		input         interface{}
		expected      float64
		expectedError bool
	}{
		{description: "duration: string", usage: "DURATION", input: "250ms", expected: 250},
		{description: "duration: bytes", usage: "DURATION", input: []byte("1.5s"), expected: 1500},
		{description: "duration: several units", usage: "DURATION", input: "1h30m", expected: 5400000},
		{description: "duration: below one millisecond", usage: "DURATION", input: "500us", expected: 0.5},
		{description: "duration: zero without a unit", usage: "DURATION", input: "0", expected: 0},
		{description: "duration: negative", usage: "DURATION", input: "-2s", expected: -2000},
		{description: "duration: integer column is unchanged", usage: "DURATION", input: int64(7), expected: 7},
		{description: "duration: numeric text is unchanged", usage: "DURATION", input: "42", expected: 42},
		{description: "duration: minus one is unchanged", usage: "DURATION", input: "-1", expected: -1},
		{description: "duration: NULL is NaN", usage: "DURATION", input: nil, expected: math.NaN()},
		{description: "duration: empty text", usage: "DURATION", input: "", expectedError: true},
		{description: "duration: not a duration", usage: "DURATION", input: "soon", expectedError: true},
		{description: "duration: PostgreSQL interval is not supported", usage: "DURATION", input: []byte("00:00:01.5"), expectedError: true},

		// The loader ignores metric_mapping, so only numbers are exported.
		{description: "mapped: integer column", usage: "MAPPEDMETRIC", input: int64(7), expected: 7},
		{description: "mapped: numeric text", usage: "MAPPEDMETRIC", input: "7", expected: 7},
		{description: "mapped: NULL is NaN", usage: "MAPPEDMETRIC", input: nil, expected: math.NaN()},
		{description: "mapped: text", usage: "MAPPEDMETRIC", input: "on", expectedError: true},

		{description: "gauge: integer", usage: "GAUGE", input: int64(7), expected: 7},
		{description: "gauge: a duration is not converted", usage: "GAUGE", input: "250ms", expectedError: true},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("creating mock database: %v", err)
			}
			t.Cleanup(func() { _ = db.Close() })
			mock.ExpectQuery("SELECT value").WillReturnRows(
				sqlmock.NewRows([]string{"value"}).AddRow(test.input),
			)

			server := &Server{
				db:                db,
				logger:            promslog.NewNopLogger(),
				metricMap:         map[string]MetricMapNamespace{},
				queryOverrides:    map[string]string{},
				wrapLargeCounters: true,
			}
			queries := fmt.Sprintf(`
test:
  query: "SELECT value"
  metrics:
    - value:
        usage: %q
        description: "Test value."
`, test.usage)
			if err := addQueries([]byte(queries), semver.MustParse("18.1.0"), server, "pg"); err != nil {
				t.Fatalf("adding queries: %v", err)
			}

			metrics, nonfatalErrors, err := queryNamespaceMapping(context.Background(), server, "test", server.metricMap["test"])
			if err != nil {
				t.Fatalf("querying namespace: %v", err)
			}
			if test.expectedError {
				if len(metrics) != 0 || len(nonfatalErrors) != 1 {
					t.Fatalf("got %d metrics and errors %v, want no metrics and one error", len(metrics), nonfatalErrors)
				}
				return
			}
			if len(metrics) != 1 || len(nonfatalErrors) != 0 {
				t.Fatalf("got %d metrics and errors %v, want one metric and no errors", len(metrics), nonfatalErrors)
			}

			if isDuration := strings.Contains(metrics[0].Desc().String(), `"test_value_milliseconds"`); isDuration != (test.usage == "DURATION") {
				t.Errorf("unexpected metric name in %s", metrics[0].Desc())
			}
			metric := &dto.Metric{}
			if err := metrics[0].Write(metric); err != nil {
				t.Fatalf("writing metric: %v", err)
			}
			got := metric.GetGauge().GetValue()
			if got != test.expected && (!math.IsNaN(got) || !math.IsNaN(test.expected)) {
				t.Errorf("value = %v, want %v", got, test.expected)
			}
		})
	}
}
