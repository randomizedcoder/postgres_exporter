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
	"bytes"
	"context"
	"database/sql/driver"
	"log/slog"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/blang/semver/v4"
	"github.com/prometheus/client_golang/prometheus"
)

func TestConversionFailuresDoNotLogValues(t *testing.T) {
	const secret = "s3cret-cell-value"

	histogramColumns := []string{"h", "h_bucket", "h_sum", "h_count"}
	tests := []struct {
		description string
		usage       ColumnUsage
		histogram   bool
		columns     []string
		row         []driver.Value
		expected    string // text that must be logged; empty means no failure
	}{
		{"valid gauge logs nothing", GAUGE, false, []string{"v"}, []driver.Value{"1.5"}, ""},
		{"valid histogram logs nothing", HISTOGRAM, true, histogramColumns, []driver.Value{"{1}", "{2}", "3", "4"}, ""},
		{"gauge from string", GAUGE, false, []string{"v"}, []driver.Value{secret}, "invalid syntax"},
		{"gauge from bytes", GAUGE, false, []string{"v"}, []driver.Value{[]byte(secret)}, "invalid syntax"},
		{"unmapped column", GAUGE, false, []string{"other"}, []driver.Value{secret}, "invalid syntax"},
		{"histogram bucket bounds", HISTOGRAM, true, histogramColumns, []driver.Value{"{" + secret + "}", "{2}", "3", "4"}, "cannot parse array"},
		{"histogram bucket values", HISTOGRAM, true, histogramColumns, []driver.Value{"{1}", "{" + secret + "}", "3", "4"}, "cannot parse array"},
		{"histogram sum", HISTOGRAM, true, histogramColumns, []driver.Value{"{1}", "{2}", secret, "4"}, "h_sum"},
		{"histogram count", HISTOGRAM, true, histogramColumns, []driver.Value{"{1}", "{2}", "3", secret}, "h_count"},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock.New() error = %v", err)
			}
			defer db.Close()

			mock.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows(tt.columns).AddRow(tt.row...))

			var logs bytes.Buffer
			logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))

			column := tt.columns[0]
			if !tt.histogram {
				column = "v"
			}
			server := &Server{
				db:          db,
				logger:      logger,
				labels:      prometheus.Labels{serverLabelName: "test"},
				metricCache: make(map[string]cachedMetrics),
				metricMap: makeDescMap(semver.MustParse("16.0.0"), prometheus.Labels{}, map[string]intermediateMetricMap{
					"ns": {columnMappings: map[string]ColumnMapping{column: {usage: tt.usage, description: "test"}}},
				}, logger, "pg"),
				queryOverrides: map[string]string{"ns": "SELECT"},
			}

			ch := make(chan prometheus.Metric, 10)
			errs := queryNamespaceMappings(context.Background(), ch, server)

			output := logs.String()
			for _, err := range errs {
				output += err.Error()
			}
			if strings.Contains(output, secret) {
				t.Errorf("database value leaked:\n%s", output)
			}
			if tt.expected == "" {
				if len(ch) != 1 || len(errs) != 0 {
					t.Errorf("got %d metrics and errors %v, want 1 metric and no errors:\n%s", len(ch), errs, output)
				}
				return
			}
			if !strings.Contains(output, tt.expected) {
				t.Errorf("output does not contain %q:\n%s", tt.expected, output)
			}
		})
	}
}

func TestDurationConversionFailureDoesNotLogValue(t *testing.T) {
	const secret = "s3cret-cell-value"

	tests := []struct {
		description string
		input       any
		expected    bool
	}{
		{"valid duration", "5ms", true},
		{"invalid string", secret, false},
		{"invalid bytes", []byte(secret), false},
		{"empty string", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			var logs bytes.Buffer
			metricMap := makeDescMap(semver.MustParse("16.0.0"), prometheus.Labels{}, map[string]intermediateMetricMap{
				"ns": {columnMappings: map[string]ColumnMapping{"v": {usage: DURATION, description: "test"}}},
			}, slog.New(slog.NewTextHandler(&logs, nil)), "pg")

			_, ok := metricMap["ns"].columnMappings["v"].conversion(tt.input)
			if ok != tt.expected {
				t.Errorf("conversion ok = %v, want %v", ok, tt.expected)
			}
			if strings.Contains(logs.String(), secret) {
				t.Errorf("database value leaked:\n%s", logs.String())
			}
			if logged := strings.Contains(logs.String(), "invalid duration"); logged == tt.expected {
				t.Errorf("failure logged = %v, want %v:\n%s", logged, !tt.expected, logs.String())
			}
		})
	}
}
