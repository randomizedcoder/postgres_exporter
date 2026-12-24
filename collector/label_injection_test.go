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

package collector

import (
	"bytes"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/promslog"
)

// Label values come from database columns. This test drives a real collector
// with values that would break out of the exposition format (or inject fake
// metrics) if label values were ever written unescaped, and asserts the
// rendered Prometheus text format neutralizes them. The escaping itself is
// performed by client_golang/expfmt; this guards the property end-to-end
// through the exporter's own collectors.
func TestLabelValuesAreEscapedInExposition(t *testing.T) {
	// Hostile database name that contains, among other things, a fake metric
	// line and comment on newlines, quotes, and backslashes.
	const hostile = "db\nfake_metric 123\n# comment \"quoted\" \\ backslash"

	inst, mock := newMockInstance(t, "14.0.0")

	rows := sqlmock.NewRows(pgStatCollectorTestColumns).
		AddRow("pid", hostile, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, nil, 0)

	mock.ExpectQuery(sanitizeQuery(statDatabaseQuery(pgStatCollectorTestColumns))).
		WillReturnRows(rows)

	c := PGStatDatabaseCollector{log: promslog.NewNopLogger().With("collector", "pg_stat_database")}

	reg := prometheus.NewRegistry()
	reg.MustRegister(asPrometheusCollector(&c, inst))

	families, err := reg.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}

	var buf bytes.Buffer
	enc := expfmt.NewEncoder(&buf, expfmt.NewFormat(expfmt.TypeTextPlain))
	for _, family := range families {
		if err := enc.Encode(family); err != nil {
			t.Fatalf("encode %s: %v", family.GetName(), err)
		}
	}
	output := buf.String()

	if !strings.Contains(output, `datname="db\nfake_metric 123\n# comment \"quoted\" \\ backslash"`) {
		t.Fatalf("expected escaped label value in output:\n%s", output)
	}

	// No injected metric line may survive: the fake metric must only ever
	// appear inside the escaped label value.
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, "fake_metric ") {
			t.Fatalf("unescaped label value injected a metric line:\n%s", output)
		}
	}
	if strings.Contains(output, "\n# comment \"") {
		t.Fatalf("unescaped label value injected a comment line:\n%s", output)
	}
}
