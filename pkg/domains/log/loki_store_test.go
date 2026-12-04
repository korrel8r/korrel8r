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

	"github.com/korrel8r/korrel8r/pkg/korrel8r"
	"github.com/korrel8r/korrel8r/pkg/result"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeLoki records query_range requests and serves labels per tenant ("" for plain Loki).
type fakeLoki struct {
	mu         sync.Mutex
	labels     map[string][]string
	labelsFail bool
	labelsReqs int
	queries    []string // LogQL of query_range requests
	paths      []string // Paths of query_range requests
}

func (f *fakeLoki) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case strings.HasSuffix(r.URL.Path, "/labels"):
		f.labelsReqs++
		if f.labelsFail {
			http.Error(w, "labels down", http.StatusInternalServerError)
			return
		}
		tenant := ""
		if rest, ok := strings.CutPrefix(r.URL.Path, "/api/logs/v1/"); ok {
			tenant, _, _ = strings.Cut(rest, "/")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": f.labels[tenant]})
	case strings.HasSuffix(r.URL.Path, "/query_range"):
		f.queries = append(f.queries, r.URL.Query().Get("query"))
		f.paths = append(f.paths, r.URL.Path)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "success",
			"data":   map[string]any{"resultType": "streams", "result": []any{}},
		})
	default:
		http.NotFound(w, r)
	}
}

func startFakeLoki(t *testing.T, f *fakeLoki) *url.URL {
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return u
}

func get(t *testing.T, s korrel8r.Store, query string) {
	t.Helper()
	q, err := NewQuery(query)
	require.NoError(t, err)
	require.NoError(t, s.Get(context.Background(), q, nil, result.NewList()))
}

const podSelector = `log:application:{"namespace":"ns","name":"p"}`
const labelSelector = `log:application:{"namespace":"ns","labels":{"app":"foo"}}`

func TestLokiStore_SelectorTranslatedToDetectedDialect(t *testing.T) {
	const or = `|json|k8s_pod_labels_app="foo" or kubernetes_labels_app="foo"`
	for _, x := range []struct {
		name   string
		labels []string
		query  string
		want   string
	}{
		{"viaq", []string{"kubernetes_namespace_name"}, podSelector,
			`{kubernetes_namespace_name="ns",kubernetes_pod_name="p"}|json`},
		{"otel", []string{"k8s_namespace_name"}, podSelector,
			`{k8s_namespace_name="ns",k8s_pod_name="p"}`},
		{"both", []string{"kubernetes_namespace_name", "k8s_namespace_name"}, podSelector,
			`{k8s_namespace_name="ns",k8s_pod_name="p"}|json`},
		{"viaq pod labels", []string{"kubernetes_namespace_name"}, labelSelector,
			`{kubernetes_namespace_name="ns"}|json|kubernetes_labels_app="foo"`},
		{"otel pod labels", []string{"k8s_namespace_name"}, labelSelector,
			`{k8s_namespace_name="ns"}|k8s_pod_labels_app="foo"`},
		{"both pod labels", []string{"kubernetes_namespace_name", "k8s_namespace_name"}, labelSelector,
			`{k8s_namespace_name="ns"}` + or},
	} {
		t.Run(x.name, func(t *testing.T) {
			f := &fakeLoki{labels: map[string][]string{"": x.labels}}
			get(t, NewLokiStore(startFakeLoki(t, f), http.DefaultClient), x.query)
			assert.Equal(t, []string{x.want}, f.queries, "exactly one query in the detected dialect")
		})
	}
}

func TestLokiStore_RawLogQLPassesThrough(t *testing.T) {
	f := &fakeLoki{labels: map[string][]string{"": {"k8s_namespace_name"}}}
	get(t, NewLokiStore(startFakeLoki(t, f), http.DefaultClient), `log:application:{kubernetes_namespace_name="ns"}|json`)
	assert.Equal(t, []string{`{kubernetes_namespace_name="ns"}|json`}, f.queries)
	assert.Zero(t, f.labelsReqs, "raw LogQL needs no dialect detection")
}

func TestLokiStore_LabelsFailureFallsBackToViaQ(t *testing.T) {
	f := &fakeLoki{labelsFail: true}
	get(t, NewLokiStore(startFakeLoki(t, f), http.DefaultClient), podSelector)
	assert.Equal(t, []string{`{kubernetes_namespace_name="ns",kubernetes_pod_name="p"}|json`}, f.queries)
}

func TestLokiStore_EmptyLabelsFallsBackToViaQ(t *testing.T) {
	f := &fakeLoki{}
	get(t, NewLokiStore(startFakeLoki(t, f), http.DefaultClient), podSelector)
	assert.Equal(t, []string{`{kubernetes_namespace_name="ns",kubernetes_pod_name="p"}|json`}, f.queries)
}

func TestLokiStackStore_DetectsPerTenant(t *testing.T) {
	f := &fakeLoki{labels: map[string][]string{
		"application": {"k8s_namespace_name"},
		"audit":       {"kubernetes_namespace_name"},
	}}
	s := NewLokiStackStore(startFakeLoki(t, f), http.DefaultClient)
	get(t, s, `log:application:{"namespace":"ns"}`)
	get(t, s, `log:audit:{"namespace":"ns"}`)
	assert.Equal(t, []string{
		`{k8s_namespace_name="ns"}`,
		`{kubernetes_namespace_name="ns"}|json`,
	}, f.queries)
	assert.Equal(t, []string{
		"/api/logs/v1/application/loki/api/v1/query_range",
		"/api/logs/v1/audit/loki/api/v1/query_range",
	}, f.paths)
}
