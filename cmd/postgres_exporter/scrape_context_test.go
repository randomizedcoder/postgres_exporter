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
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/prometheus-community/postgres_exporter/collector"
	"github.com/prometheus-community/postgres_exporter/config"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/common/promslog"
)

// TestHandleProbeBoundedByCollectionTimeout is the regression test for the
// probe request timeout: a target that drops packets must not hold the
// request (and its --web.max-requests slot) past the collection timeout.
// Before the fix, the connection attempt was bounded only by the
// operating-system TCP timeout (~2 minutes).
func TestHandleProbeBoundedByCollectionTimeout(t *testing.T) {
	authHandler, err := config.NewHandler(prometheus.NewRegistry())
	if err != nil {
		t.Fatalf("NewHandler() error = %v", err)
	}
	cfg := config.NewConfigWithDefaults()
	cfg.CollectionTimeout = 500 * time.Millisecond

	handler := handleProbe(promslog.NewNopLogger(), authHandler, cfg)

	// A host in a non-routable network: packets are dropped rather than
	// refused, so the dial hangs instead of failing. If the environment
	// refuses the connection instead, the probe returns even faster; the
	// assertion is an upper bound either way.
	request := httptest.NewRequest(http.MethodGet, "/probe?target=10.255.255.1:5432", nil)
	response := httptest.NewRecorder()

	start := time.Now()
	handler.ServeHTTP(response, request)
	elapsed := time.Since(start)

	if limit := cfg.CollectionTimeout + 3*time.Second; elapsed > limit {
		t.Fatalf("probe took %v; want bounded by collection timeout (%v) plus slack", elapsed, cfg.CollectionTimeout)
	}
}

func TestBindScrapeContext(t *testing.T) {
	pgc, err := collector.NewPostgresCollector(promslog.NewNopLogger(), nil, "host=/nonexistent", nil)
	if err != nil {
		t.Fatalf("NewPostgresCollector() error = %v", err)
	}

	plain := prometheus.NewGauge(prometheus.GaugeOpts{Name: "plain"})

	bound := bindScrapeContext(context.Background(), []prometheus.Collector{pgc, plain})

	if _, ok := bound[0].(requestContextCollector); !ok {
		t.Fatalf("context-aware collector was not wrapped: %T", bound[0])
	}
	if bound[1] != prometheus.Collector(plain) {
		t.Fatalf("plain collector must be passed through unchanged, got %T", bound[1])
	}
}
