// Copyright: This file is part of korrel8r, released under https://github.com/korrel8r/korrel8r/blob/main/LICENSE

package log

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/korrel8r/korrel8r/internal/pkg/loki"
	"github.com/stretchr/testify/assert"
)

// fakeLabels serves /labels responses per tenant ("" for plain Loki) and counts requests.
type fakeLabels struct {
	mu     sync.Mutex
	labels map[string][]string
	status int
	count  int
}

func (f *fakeLabels) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.count++
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	tenant := ""
	if rest, ok := strings.CutPrefix(r.URL.Path, "/api/logs/v1/"); ok {
		tenant, _, _ = strings.Cut(rest, "/")
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": f.labels[tenant]})
}

func (f *fakeLabels) requests() int { f.mu.Lock(); defer f.mu.Unlock(); return f.count }

func newTestDetector(t *testing.T, f *fakeLabels, now *time.Time) *dialectDetector {
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	base, _ := url.Parse(srv.URL)
	d := newDialectDetector(loki.New(srv.Client(), base), time.Minute)
	d.now = func() time.Time { return *now }
	return d
}

func TestDialectDetector_Detect(t *testing.T) {
	for _, x := range []struct {
		name   string
		labels []string
		want   Dialect
	}{
		{"otel", []string{"k8s_namespace_name", "app"}, OTEL},
		{"viaq", []string{"kubernetes_namespace_name", "log_type"}, ViaQ},
		{"both", []string{"kubernetes_namespace_name", "k8s_namespace_name"}, Both},
		{"empty", nil, ViaQ},
	} {
		t.Run(x.name, func(t *testing.T) {
			now := time.Unix(1000, 0)
			d := newTestDetector(t, &fakeLabels{labels: map[string][]string{"": x.labels}}, &now)
			assert.Equal(t, x.want, d.Detect(context.Background(), "", nil))
		})
	}
}

func TestDialectDetector_FailureFallsBackToViaQ(t *testing.T) {
	now := time.Unix(1000, 0)
	f := &fakeLabels{status: http.StatusInternalServerError}
	d := newTestDetector(t, f, &now)
	ctx := context.Background()
	assert.Equal(t, ViaQ, d.Detect(ctx, "", nil))
	// Failure is not cached, a recovered Loki is detected on the next call.
	f.mu.Lock()
	f.status, f.labels = 0, map[string][]string{"": {"k8s_namespace_name"}}
	f.mu.Unlock()
	assert.Equal(t, OTEL, d.Detect(ctx, "", nil))
}

func TestDialectDetector_Cache(t *testing.T) {
	now := time.Unix(1000, 0)
	f := &fakeLabels{labels: map[string][]string{"": {"k8s_namespace_name"}}}
	d := newTestDetector(t, f, &now)
	ctx := context.Background()
	d.Detect(ctx, "", nil)
	d.Detect(ctx, "", nil)
	assert.Equal(t, 1, f.requests(), "second call within TTL must be cached")
	now = now.Add(2 * time.Minute)
	d.Detect(ctx, "", nil)
	assert.Equal(t, 2, f.requests(), "call after TTL must refresh")
}

func TestDialectDetector_PerTenant(t *testing.T) {
	now := time.Unix(1000, 0)
	f := &fakeLabels{labels: map[string][]string{
		"application": {"k8s_namespace_name"},
		"audit":       {"kubernetes_namespace_name"},
	}}
	d := newTestDetector(t, f, &now)
	ctx := context.Background()
	assert.Equal(t, OTEL, d.Detect(ctx, "application", nil))
	assert.Equal(t, ViaQ, d.Detect(ctx, "audit", nil))
	assert.Equal(t, 2, f.requests())
}
