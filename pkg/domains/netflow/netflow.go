// Copyright: This file is part of korrel8r, released under https://github.com/korrel8r/korrel8r/blob/main/LICENSE

package netflow

import (
	"context"
	_ "embed"
	"fmt"
	"hash/maphash"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/korrel8r/korrel8r/internal/pkg/json"
	"github.com/korrel8r/korrel8r/internal/pkg/loki"
	"github.com/korrel8r/korrel8r/pkg/config"
	"github.com/korrel8r/korrel8r/pkg/domains/k8s"
	"github.com/korrel8r/korrel8r/pkg/korrel8r"
	"github.com/korrel8r/korrel8r/pkg/korrel8r/impl"
)

var _ = impl.AssertDomainTypes(Domain, Object{}, Class{}, Query(""), &stackStore{})

// Domain for log records produced by openshift-logging.
//
// There are several possible log store configurations:
// - Default LokiStack store on current Openshift cluster: `{}`
// - Remote LokiStack: `{ "lokiStack": "https://url-of-lokistack"}`
// - Plain Loki store: `{ "loki": "https://url-of-loki"}`
//
//go:embed doc.md
var description string

var Domain = domain{Domain: impl.NewDomain("netflow", description, Class{})}

type domain struct{ *impl.Domain }

func (d domain) Query(s string) (korrel8r.Query, error) {
	_, s, err := impl.ParseQuery(d, s)
	if err != nil {
		return nil, err
	}
	return Query(s), nil
}

const (
	StoreKeyLoki      = "loki"
	StoreKeyLokiStack = "lokiStack"
)

func (domain) Store(s any) (korrel8r.Store, error) {
	cs, err := impl.TypeAssert[config.Store](s)
	if err != nil {
		return nil, err
	}
	hc, err := k8s.NewHTTPClient(cs)
	if err != nil {
		return nil, err
	}

	loki, lokiStack := cs[StoreKeyLoki], cs[StoreKeyLokiStack]
	switch {

	case loki != "" && lokiStack != "":
		return nil, fmt.Errorf("can't set both loki and lokiStack URLs")

	case loki != "":
		u, err := url.Parse(loki)
		if err != nil {
			return nil, err
		}
		return NewPlainLokiStore(u, hc)

	case lokiStack != "":
		u, err := url.Parse(lokiStack)
		if err != nil {
			return nil, err
		}
		return NewLokiStackStore(u, hc)

	default:
		return nil, fmt.Errorf("must set one of loki or lokiStack URLs")
	}
}

// TypeToK8s converts a netflow type string to a k8s class string.
func TypeToK8s(netflowType string) string {
	switch netflowType {
	case "Deployment", "DaemonSet", "StatefulSet", "ReplicaSet":
		return fmt.Sprintf("k8s:%v.v1.apps", netflowType)
	default:
		return fmt.Sprintf("k8s:%v.v1", netflowType)
	}
}

// TemplateFuncs for the netflow domain.
//
//	netflowTypeToK8s string
//	  converts a netflow type string to a k8s class string.
func (domain) TemplateFuncs() map[string]any {
	return map[string]any{
		"netflowTypeToK8s": TypeToK8s,
	}
}

// There is only a single class, named "netflow	".
type Class struct{}

func (c Class) Domain() korrel8r.Domain { return Domain }
func (c Class) Name() string            { return "network" }
func (c Class) String() string          { return korrel8r.ClassString(c) }

func (c Class) Unmarshal(data []byte) (korrel8r.Object, error) {
	return impl.UnmarshalAs[Object](data)
}

// ID is a hash constructed from "interesting" attributes defined in idKeys.
//
// A shared seed keeps IDs stable within a process.
func (c Class) ID(ko korrel8r.Object) any {
	o, _ := ko.(Object)
	var h maphash.Hash
	h.SetSeed(idSeed)
	for _, k := range idKeys {
		writeValue(&h, o[k])
	}
	return h.Sum64()
}

// writeValue hashes v. Values with non-comparable dynamic types (nested JSON
// maps/slices) are ignored: idKeys identify simple attributes, so a nested
// value is unexpected data and contributes nothing to the ID.
func writeValue(h *maphash.Hash, v any) {
	if t := reflect.TypeOf(v); t != nil && t.Comparable() {
		maphash.WriteComparable[any](h, v)
	}
}

// Object is a map holding netflow entries
type Object map[string]any

func NewObject(entry *loki.Log) Object {
	// Netflow records are flat JSON objects. Pre-size the map to avoid repeated
	// growth while decoding; commas in nested values only cause harmless over-allocation.
	capacity := len(entry.Labels)
	if len(entry.Body) > 2 {
		capacity += strings.Count(entry.Body, ",") + 1
	}
	o := make(Object, capacity)
	_ = json.UnmarshalString(entry.Body, &o)
	for k, v := range entry.Labels {
		o[k] = v
	}
	return o
}

// Query is a LogQL query string
type Query string

func NewQuery(logQL string) korrel8r.Query { return Query(strings.TrimSpace(logQL)) }

func (q Query) Class() korrel8r.Class { return Class{} }
func (q Query) Data() string          { return string(q) }
func (q Query) String() string        { return korrel8r.QueryString(q) }

// NewLokiStackStore returns a store that uses a LokiStack observatorium-style URLs.
func NewLokiStackStore(base *url.URL, h *http.Client) (korrel8r.Store, error) {
	return &stackStore{store: store{Client: loki.New(h, base), Store: impl.NewStore(Domain)}}, nil
}

// NewPlainLokiStore returns a store that uses plain Loki URLs.
func NewPlainLokiStore(base *url.URL, h *http.Client) (korrel8r.Store, error) {
	return &store{Client: loki.New(h, base), Store: impl.NewStore(Domain)}, nil
}

type store struct {
	*loki.Client
	*impl.Store
}

func (store) Domain() korrel8r.Domain { return Domain }
func (s *store) Get(ctx context.Context, query korrel8r.Query, c *korrel8r.Constraint, result korrel8r.Appender) error {
	// Type assertion errors are not store errors, treat as "not found".
	q, ok := query.(Query)
	if !ok {
		return nil
	}
	return s.Client.Get(ctx, q.Data(), c, func(e *loki.Log) { result.Append(NewObject(e)) })
}

type stackStore struct{ store }

func (stackStore) Domain() korrel8r.Domain { return Domain }
func (s *stackStore) Get(ctx context.Context, query korrel8r.Query, c *korrel8r.Constraint, result korrel8r.Appender) error {
	// Type assertion errors are not store errors, treat as "not found".
	q, ok := query.(Query)
	if !ok {
		return nil
	}

	return s.GetStack(ctx, q.Data(), "network", c, func(e *loki.Log) { result.Append(NewObject(e)) })
}

// Attributes to use when constructing an ID for de-duplication.
// Choose attributes that help identify endpoints and don't vary during a single conversation.
var idKeys = []string{
	"SrcK8S_Name",
	"SrcSubnetLabel",
	"AgentIP",
	"DstK8S_OwnerType",
	"Proto",
	"SrcK8S_OwnerType",
	"DnsErrno",
	"DstPort",
	"DstSubnetLabel",
	"SrcK8S_Namespace",
	"SrcK8S_Type",
	"DstK8S_Name",
	"DstMac",
	"K8S_FlowLayer",
	"SrcAddr",
	"SrcPort",
	"service_name",
	"DstK8S_HostName",
	"DstK8S_Type",
	"SrcMac",
	"DstAddr",
	"DstK8S_HostIP",
	"DstK8S_Namespace",
	"DstK8S_OwnerName",
	"IfDirections",
	"SrcK8S_HostIP",
	"SrcK8S_HostName",
	"SrcK8S_OwnerName",
	"Dscp",
}

// idSeed is the shared hash seed so identical objects always produce the
// same ID within a process. A per-Hash random seed would break dedup.
var idSeed = maphash.MakeSeed()
