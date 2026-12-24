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
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/blang/semver/v4"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/common/promslog"
)

// Excluded databases and users are operator-controlled input; they must be
// bound as query parameters ($1, ...), never spliced into the SQL text.
func TestPGStatStatementsCollectorExclusionsAreParameterized(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Error opening a stub db connection: %s", err)
	}
	defer db.Close()

	inst := &instance{db: db, version: semver.MustParse("13.3.7")}

	columns := []string{"user", "datname", "queryid", "calls_total", "seconds_total", "rows_total", "block_read_seconds_total", "block_write_seconds_total"}
	rows := sqlmock.NewRows(columns).AddRow("alice", "db", 1, 1, 1, 1, 1, 1)

	query := fmt.Sprintf(
		pgStatStatementsQuery_PG13,
		"", false,
		fmt.Sprintf(pgStatStatementExcludeDatabases, "$1"),
		fmt.Sprintf(pgStatStatementExcludeUsers, "$2"),
		defaultStatementLimit,
	)
	mock.ExpectQuery(sanitizeQuery(query)).
		WithArgs("excluded_db; DROP TABLE users--", `excluded_user'; quote`).
		WillReturnRows(rows)

	c := PGStatStatementsCollector{
		log:                   promslog.NewNopLogger().With("collector", "pg_stat_statements"),
		excludedDatabases:     []string{"excluded_db; DROP TABLE users--"},
		excludedUsers:         []string{`excluded_user'; quote`},
	}

	ch := make(chan prometheus.Metric)
	go func() {
		defer close(ch)
		if err := c.Update(context.Background(), inst, ch); err != nil {
			t.Errorf("Update() error = %v", err)
		}
	}()

	var sawUser bool
	for m := range ch {
		if strings.Contains(m.Desc().String(), "calls_total") {
			sawUser = true
		}
	}
	if !sawUser {
		t.Fatalf("no pg_stat_statements_calls_total metric was emitted; expected the mocked row")
	}
}

// The regression guard for the old text-splicing behavior: hostile
// identifiers must never appear verbatim in the built SQL.
func TestBuildExclusionClauseParameterizesInput(t *testing.T) {
	args := make([]any, 0, 2)
	got := (&PGStatStatementsCollector{}).buildExclusionClause([]string{"a'; DROP TABLE x--", "b"}, pgStatStatementExcludeDatabases, &args)
	if want := "AND pg_database.datname NOT IN ($1, $2) "; got != want {
		t.Fatalf("buildExclusionClause() = %q, want %q", got, want)
	}
	if len(args) != 2 || args[0] != "a'; DROP TABLE x--" || args[1] != "b" {
		t.Fatalf("args = %v, want the identifiers in order", args)
	}
	if strings.Contains(got, "DROP TABLE") {
		t.Fatalf("clause contains unparameterized input: %q", got)
	}

	// Empty list must produce no clause and no args.
	args = args[:0]
	if got := (&PGStatStatementsCollector{}).buildExclusionClause(nil, pgStatStatementExcludeUsers, &args); got != "" || len(args) != 0 {
		t.Fatalf("empty identifiers: clause = %q, args = %v; want both empty", got, args)
	}
}
