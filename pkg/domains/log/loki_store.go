// Copyright: This file is part of korrel8r, released under https://github.com/korrel8r/korrel8r/blob/main/LICENSE

package log

import (
	"context"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/korrel8r/korrel8r/internal/pkg/loki"
	"github.com/korrel8r/korrel8r/pkg/korrel8r"
	"github.com/korrel8r/korrel8r/pkg/korrel8r/impl"
)

// lokiStore is a store for plain Loki, or for LokiStack if stack is true.
// A LokiStack tenant is the query class.
type lokiStore struct {
	*impl.Store
	*loki.Client
	stack    bool
	dialects *dialectDetector
}

func newLokiStore(base *url.URL, h *http.Client, stack bool) *lokiStore {
	c := loki.New(h, base)
	return &lokiStore{Client: c, Store: impl.NewStore(Domain), stack: stack, dialects: newDialectDetector(c, dialectTTL)}
}

// NewLokiStore returns a store that uses plain Loki URLs.
func NewLokiStore(base *url.URL, h *http.Client) korrel8r.Store { return newLokiStore(base, h, false) }

// NewLokiStackStore returns a store that uses a LokiStack observatorium-style URLs.
func NewLokiStackStore(base *url.URL, h *http.Client) korrel8r.Store {
	return newLokiStore(base, h, true)
}

func (s *lokiStore) Get(ctx context.Context, query korrel8r.Query, constraint *korrel8r.Constraint, r korrel8r.Appender) error {
	// Type assertion errors are not store errors, treat as "not found".
	q, ok := query.(*Query)
	if !ok {
		return nil
	}
	tenant := ""
	if s.stack {
		tenant = string(q.class)
	}
	// A raw LogQL query is passed through, apart from parseJSON.
	// A container selector is translated to the label dialect detected in the store.
	logQL := parseJSON(q.logQL)
	if q.direct != nil {
		logQL = q.direct.LogQL(s.dialects.Detect(ctx, tenant, constraint))
	}
	collect := func(l *loki.Log) { r.Append(newObject(l)) }
	if s.stack {
		return s.GetStack(ctx, logQL, tenant, constraint, collect)
	}
	return s.Client.Get(ctx, logQL, constraint, collect)
}

var jsonRE = regexp.MustCompile(`\|\s*json\b`)

func parseJSON(logql string) string {
	if !jsonRE.MatchString(logql) {
		return logql + "|json"
	}
	return logql
}

func newObject(l *loki.Log) Object {
	// Reserve room for labels, metadata, body, and synthesized timestamps.
	o := make(Object, len(l.Metadata)+len(l.Labels)+3)
	maps.Copy(o, l.Metadata)
	maps.Copy(o, l.Labels)
	if o[AttrMessage] != "" && o[Attr_Timestamp] != "" { // This is a ViaQ log
		// For Viaq logs, use "message" field as body.
		o[AttrBody] = o[AttrMessage]
	} else {
		// For non-Viaq, use the log body as body.
		o[AttrBody] = l.Body
	}
	// Copy @timestamp or _timestamp fields to timestamp.
	if o[AttrTimestamp] == "" && o[Attr_Timestamp] != "" {
		o[AttrTimestamp] = o[Attr_Timestamp]
	}
	if o[AttrObservedTimestamp] == "" {
		o[AttrObservedTimestamp] = l.Time.Format(time.RFC3339Nano)
	}
	// Ignore JSON parsing errors, expected for non-JSON logs.
	if o["__error__"] == "JSONParserErr" {
		delete(o, "__error__")
		delete(o, "__error_details__")
	}
	return o
}
