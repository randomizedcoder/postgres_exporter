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
	"fmt"
	"net/http"

	"github.com/prometheus-community/postgres_exporter/collector"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// requestContextCollector bounds a collector's collection to the lifetime of
// an HTTP request: the per-collection timeout derives from the request
// context, so client disconnects and request deadlines abort the scrape,
// including connection establishment.
type requestContextCollector struct {
	inner collectorWithContext
	ctx   context.Context
}

// collectorWithContext is implemented by both runtime collector paths.
type collectorWithContext interface {
	prometheus.Collector
	CollectWithContext(ctx context.Context, ch chan<- prometheus.Metric)
}

func (c requestContextCollector) Describe(ch chan<- *prometheus.Desc) { c.inner.Describe(ch) }

func (c requestContextCollector) Collect(ch chan<- prometheus.Metric) {
	c.inner.CollectWithContext(c.ctx, ch)
}

// bindScrapeContext wraps every collector that supports it so its collection
// runs under ctx. Collectors without context support are passed through
// unchanged.
func bindScrapeContext(ctx context.Context, collectors []prometheus.Collector) []prometheus.Collector {
	bound := make([]prometheus.Collector, len(collectors))
	for i, c := range collectors {
		if withCtx, ok := c.(collectorWithContext); ok {
			bound[i] = requestContextCollector{inner: withCtx, ctx: ctx}
			continue
		}
		bound[i] = c
	}
	return bound
}

// newScrapeHandler serves collectors from a single registry, so that they are
// collected concurrently within a scrape.
func newScrapeHandler(collectors ...prometheus.Collector) (http.Handler, error) {
	registry := prometheus.NewRegistry()
	for _, c := range collectors {
		if err := registry.Register(c); err != nil {
			return nil, err
		}
	}
	return promhttp.HandlerFor(registry, promhttp.HandlerOpts{}), nil
}

// serveScrape serves collectors for the current request only. The scrape is
// bound to ctx, so it ends when the request does.
func serveScrape(ctx context.Context, w http.ResponseWriter, r *http.Request, collectors ...prometheus.Collector) {
	handler, err := newScrapeHandler(bindScrapeContext(ctx, collectors)...)
	if err != nil {
		http.Error(w, fmt.Sprintf("could not register collectors: %v", err), http.StatusInternalServerError)
		return
	}
	handler.ServeHTTP(w, r)
}

// writeFilterError reports collect[] or exclude[] parameters that
// collector.Runtime.FilteredCollectors rejected.
func writeFilterError(w http.ResponseWriter, err error) {
	http.Error(w, fmt.Sprintf("invalid collect[]/exclude[] parameters: %v", err), http.StatusBadRequest)
}

func handleMetrics(exporterMetrics prometheus.Collector, runtime *collector.Runtime) (http.Handler, error) {
	unfiltered, err := newScrapeHandler(append([]prometheus.Collector{exporterMetrics}, runtime.Collectors()...)...)
	if err != nil {
		return nil, err
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		params := r.URL.Query()
		include, exclude := params["collect[]"], params["exclude[]"]
		if len(include) == 0 && len(exclude) == 0 {
			unfiltered.ServeHTTP(w, r)
			return
		}
		collectors, err := runtime.FilteredCollectors(include, exclude)
		if err != nil {
			writeFilterError(w, err)
			return
		}
		serveScrape(r.Context(), w, r, append([]prometheus.Collector{exporterMetrics}, collectors...)...)
	}), nil
}
