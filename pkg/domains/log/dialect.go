// Copyright: This file is part of korrel8r, released under https://github.com/korrel8r/korrel8r/blob/main/LICENSE

package log

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/korrel8r/korrel8r/internal/pkg/logging"
	"github.com/korrel8r/korrel8r/internal/pkg/loki"
	"github.com/korrel8r/korrel8r/pkg/korrel8r"
)

var log = logging.Log()

// Dialect is the label naming convention in use in a Loki store.
type Dialect int

const (
	// ViaQ stream labels are "kubernetes_*", log bodies are JSON with pod labels in the body.
	ViaQ Dialect = iota
	// OTEL stream labels are "k8s_*", pod labels are structured metadata.
	OTEL
	// Both has both sets of stream labels, for example a LokiStack that is migrating to OTEL adds OTEL
	// stream labels to ViaQ format logs. Stores can have ViaQ and OTEL format logs at the same time.
	Both
)

const dialectTTL = 5 * time.Minute // How long a detected dialect is cached.

// dialectDetector detects the label dialect of a Loki store using the Loki labels API.
// Results are cached per tenant (empty tenant for a plain Loki).
// The cache ignores the query time range: it is a heuristic with a short TTL.
type dialectDetector struct {
	client *loki.Client
	ttl    time.Duration
	now    func() time.Time // For testing.

	mu    sync.Mutex
	cache map[string]cachedDialect
}

type cachedDialect struct {
	dialect Dialect
	expires time.Time
}

func newDialectDetector(c *loki.Client, ttl time.Duration) *dialectDetector {
	return &dialectDetector{client: c, ttl: ttl, now: time.Now, cache: map[string]cachedDialect{}}
}

// Detect returns the dialect for the tenant. It never fails: if the labels cannot
// be read, or neither dialect is found, it returns ViaQ. Failures are not cached.
// If both are present it returns Both.
func (d *dialectDetector) Detect(ctx context.Context, tenant string, c *korrel8r.Constraint) Dialect {
	d.mu.Lock()
	hit, ok := d.cache[tenant]
	d.mu.Unlock()
	if ok && d.now().Before(hit.expires) {
		return hit.dialect
	}
	labels, err := d.client.Labels(ctx, tenant, c.GetStart(), c.GetEnd())
	if err != nil {
		log.V(3).Info("Loki dialect detection failed, assuming ViaQ", "tenant", tenant, "error", err)
		return ViaQ
	}
	dialect := ViaQ
	if slices.Contains(labels, "k8s_namespace_name") {
		dialect = OTEL
		if slices.Contains(labels, "kubernetes_namespace_name") {
			dialect = Both
		}
	}
	d.mu.Lock()
	d.cache[tenant] = cachedDialect{dialect: dialect, expires: d.now().Add(d.ttl)}
	d.mu.Unlock()
	return dialect
}
