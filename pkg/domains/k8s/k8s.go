// Copyright: This file is part of korrel8r, released under https://github.com/korrel8r/korrel8r/blob/main/LICENSE

package k8s

import (
	"cmp"
	"context"
	_ "embed"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/korrel8r/korrel8r/internal/pkg/json"
	"github.com/korrel8r/korrel8r/internal/pkg/logging"
	"github.com/korrel8r/korrel8r/pkg/korrel8r"
	"github.com/korrel8r/korrel8r/pkg/korrel8r/impl"
	"github.com/korrel8r/korrel8r/pkg/unique"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

//go:embed doc.md
var description string

var (
	log    = logging.Log()
	Domain = newDomain()
)

type Class schema.GroupVersionKind

type Object = map[string]any

type Query struct {
	Selector
	class Class // class is the underlying k8s.Class object. Implied by query name prefix.
}

// Selector for k8s queries.
type Selector struct {
	// Namespace restricts the search to a namespace (optional).
	Namespace string `json:"namespace,omitempty"`
	// Name of the object (optional).
	Name string `json:"name,omitempty"`
	// Labels restricts the search to objects with matching label values (optional)
	Labels client.MatchingLabels `json:"labels,omitempty"`
	// Fields restricts the search to objects with matching field values (optional)
	Fields client.MatchingFields `json:"fields,omitempty"`
}

// Store presents the Kubernetes API server as a korrel8r.Store.
//
// Uses the default kube config to connect to the cluster, no additional configuration is needed.
//
//	 stores:
//		  domain: k8s
type Store struct {
	domain   *domain
	cfg      *rest.Config
	c        client.WithWatch
	base     *url.URL
	discover discovery.DiscoveryInterface
}

// Validate interfaces
var _ = impl.AssertDomainTypes(Domain, Object(nil), Class{}, &Query{}, &Store{})
var _ korrel8r.GrowingDomain = Domain

// domain implementation
type domain struct {
	m         sync.Mutex
	resources map[korrel8r.Class]metav1.APIResource
	groups    map[string]*metav1.APIGroup
	classes   unique.Set[korrel8r.Class]
	version   atomic.Int64 // Number of classes added after the built-in defaults, read without locking.
	watchMu   sync.Mutex
	watcher   *crdWatcher // Current CRD watcher, nil if none started.
}

func newDomain() *domain {
	d := &domain{
		resources: map[korrel8r.Class]metav1.APIResource{},
		groups:    map[string]*metav1.APIGroup{},
		classes:   unique.NewSet[korrel8r.Class](),
	}
	d.addClasses(nil, defaultResources)
	d.version.Store(0) // Built-in defaults are not additions.
	return d
}

func (d *domain) Name() string        { return "k8s" }
func (d *domain) String() string      { return d.Name() }
func (d *domain) Description() string { return description }

func (d *domain) Classes() []korrel8r.Class {
	d.m.Lock()
	defer d.m.Unlock()
	classes := d.classes.List()
	slices.SortFunc(classes, func(a, b korrel8r.Class) int { return cmp.Compare(a.String(), b.String()) })
	return classes
}

func nonBlank(v1, v2 string) string {
	if v1 == "" {
		return v2
	}
	return v1
}

// addClasses adds new classes and updates metadata for existing classes.
func (d *domain) addClasses(groups []*metav1.APIGroup, resourceLists []*metav1.APIResourceList) {
	d.m.Lock()
	defer d.m.Unlock()
	for _, g := range groups {
		d.groups[g.Name] = g // Preferred versions can change as CRDs are updated.
	}
	for _, l := range resourceLists {
		gv, err := schema.ParseGroupVersion(l.GroupVersion)
		if err != nil || gv.Version == "" || gv.Version[0] != 'v' {
			continue
		}
		for _, r := range l.APIResources {
			if strings.Contains(r.Name, "/") {
				continue // Skip subresources (e.g. "pods/status")
			}
			gvk := schema.GroupVersionKind{
				Group:   nonBlank(r.Group, gv.Group),
				Version: nonBlank(r.Version, gv.Version),
				Kind:    r.Kind,
			}
			c := Class(gvk)
			d.resources[c] = r // Resource name and scope can change without changing the class.
			if d.classes.Has(c) {
				continue
			}
			d.classes.Add(c)
			d.version.Add(1)
			// Make sure every known resource has a group with a preferred version.
			if _, ok := d.groups[gvk.Group]; !ok {
				gvd := metav1.GroupVersionForDiscovery{
					Version:      gvk.Version,
					GroupVersion: gvk.GroupVersion().String(),
				}
				d.groups[gvk.Group] = &metav1.APIGroup{
					Name:             gvk.Group,
					Versions:         []metav1.GroupVersionForDiscovery{gvd},
					PreferredVersion: gvd,
				}
			}
		}
	}
}

// ClassVersion increases whenever classes are added.
// It is updated with the lock held after classes are added, so classes are visible to
// callers that see the new version. Lock-free so the engine can check it cheaply.
func (d *domain) ClassVersion() int { return int(d.version.Load()) }

// refresh adds newly discovered classes. Discovery errors are logged and partial results used,
// since partial failure is common (e.g. an unavailable aggregated API).
func (d *domain) refresh(di discovery.DiscoveryInterface) {
	groups, resources, err := di.ServerGroupsAndResources()
	if err != nil {
		log.V(1).Info("k8s discovery error, continuing", "error", err)
	}
	d.addClasses(groups, resources)
}

// Store connects to the kube config default cluster. The config parameter is ignored.
func (d *domain) Store(any) (korrel8r.Store, error) { return d.NewStore(nil, nil) }

// classRE regexp matching for KIND[.VERSION][.GROUP]
var classRE = regexp.MustCompile(`^([^./]+)(?:\.(v[0-9]+(?:(?:alpha|beta)[0-9]*)?))?(?:\.([^/]*))?$`)

// Class returns a named class. Returns nil if the class cannot be found on the cluster.
// If version is missing from name, attempt to use the cluster preferred version.
func (d *domain) Class(name string) korrel8r.Class {
	m := classRE.FindStringSubmatch(name)
	if m == nil {
		return nil
	}
	gvk := schema.GroupVersionKind{Kind: m[1], Version: m[2], Group: m[3]}
	d.m.Lock()
	defer d.m.Unlock()
	if gvk.Version == "" {
		g := d.groups[gvk.Group]
		if g == nil {
			return nil
		}
		gvk.Version = g.PreferredVersion.Version
	}
	c := Class(gvk)
	if !d.classes.Has(c) {
		return nil
	}
	return c
}

func (d *domain) Query(s string) (korrel8r.Query, error) {
	class, query, err := impl.UnmarshalQueryString[Query](d, s)
	if err != nil {
		return nil, err
	}
	query.class = class.(Class)
	return &query, nil
}

// NewStore creates a new k8s store.
// Called with nil, nil uses default kube config values.
func (d *domain) NewStore(c client.WithWatch, cfg *rest.Config) (*Store, error) {
	var err error
	if cfg == nil {
		cfg, err = GetConfig()
		if err != nil {
			return nil, err
		}
	}
	if c == nil {
		c, err = NewClient(cfg)
		if err != nil {
			return nil, err
		}
	}
	dc, err := discovery.NewDiscoveryClientForConfig(cfg)
	if err != nil {
		return nil, err
	}
	return d.NewStoreWithDiscovery(c, cfg, dc)
}

// NewStoreWithDiscovery creates a store with the specified discovery interface.
// Intended for tests with a fake client and discovery.
func (d *domain) NewStoreWithDiscovery(c client.WithWatch, cfg *rest.Config, di discovery.DiscoveryInterface) (*Store, error) {
	host := cfg.Host
	if host == "" {
		host = "localhost"
	}
	base, _, err := rest.DefaultServerURL(host, cfg.APIPath, schema.GroupVersion{}, true)
	if err != nil {
		return nil, err
	}
	d.refresh(di)
	d.startWatch(c, di)
	return &Store{domain: d, cfg: cfg, c: c, base: base, discover: di}, nil
}

func (c Class) ID(o korrel8r.Object) any {
	if o, _ := o.(Object); o != nil {
		return client.ObjectKeyFromObject(ToUnstructured(o))
	}
	return nil
}

func (c Class) Preview(o korrel8r.Object) string {
	switch o := o.(type) {
	case *corev1.Event:
		return o.Message
	default:
		return fmt.Sprintf("%v", c.ID(o))
	}
}

func (c Class) Domain() korrel8r.Domain      { return Domain }
func (c Class) String() string               { return korrel8r.ClassString(c) }
func (c Class) GVK() schema.GroupVersionKind { return schema.GroupVersionKind(c) }

func (c Class) Name() string {
	w := &strings.Builder{}
	fmt.Fprintf(w, "%v.%v", c.Kind, c.Version)
	if c.Group != "" {
		fmt.Fprintf(w, ".%v", c.Group)
	}
	return w.String()
}

func (c Class) Unmarshal(b []byte) (korrel8r.Object, error) {
	o := c.New()
	err := json.Unmarshal(b, &o)
	return stripUnused(o), err
}

func (c Class) New() Object {
	u := &unstructured.Unstructured{}
	u.GetObjectKind().SetGroupVersionKind(c.GVK())
	return FromUnstructured(u)
}

// Namespaced returns true if the k8s resource represented by this class is namespaced
func (c Class) Namespaced() bool {
	Domain.m.Lock()
	defer Domain.m.Unlock()
	ns := Domain.resources[c]
	return ns.Namespaced
}

func NewQuery(c Class, s Selector) *Query { return &Query{class: c, Selector: s} }

func (q *Query) Class() korrel8r.Class { return q.class }
func (q *Query) Data() string          { b, _ := json.Marshal(q); return string(b) }
func (q *Query) String() string        { return korrel8r.QueryString(q) }

func (s *Store) Domain() korrel8r.Domain  { return s.domain }
func (s *Store) Client() client.WithWatch { return s.c }
func (s *Store) Config() *rest.Config     { return s.cfg }

func (s *Store) Get(ctx context.Context, query korrel8r.Query, c *korrel8r.Constraint, result korrel8r.Appender) (err error) {
	// "not found" is not an error, return nil for not found errors
	defer func() {
		if apierrors.IsNotFound(err) || meta.IsNoMatchError(err) {
			err = nil
		}
	}()
	// Type assertion errors are not store errors, treat as "not found".
	q, ok := query.(*Query)
	if !ok {
		return nil
	}
	class, ok := query.Class().(Class)
	if !ok {
		return nil
	}
	gvk := class.GVK()
	if _, err := s.c.RESTMapper().RESTMappingWithContext(ctx, gvk.GroupKind(), gvk.Version); err != nil {
		return err
	}
	appender := korrel8r.AppenderFunc(func(objs ...korrel8r.Object) {
		for _, o := range objs {
			// Include only objects created before or during the constraint interval.
			if c.CompareTime(ToUnstructured(o.(Object)).GetCreationTimestamp().Time) <= 0 {
				result.Append(stripUnused(o.(Object)))
			}
		}
	})
	if q.Name != "" { // Request for single object.
		err = s.getObject(ctx, q, appender)
	} else {
		err = s.getList(ctx, q, appender, c)
	}
	return err
}

func (s *Store) getObject(ctx context.Context, q *Query, result korrel8r.Appender) error {
	u := ToUnstructured(q.class.New())
	if err := s.c.Get(ctx, types.NamespacedName{Namespace: q.Namespace, Name: q.Name}, u); err != nil {
		return err
	}
	result.Append(FromUnstructured(u))
	return nil
}

func (s *Store) getList(ctx context.Context, q *Query, result korrel8r.Appender, c *korrel8r.Constraint) (err error) {
	gvk := q.class.GVK()
	list := &unstructured.UnstructuredList{}
	list.SetGroupVersionKind(gvk.GroupVersion().WithKind(gvk.Kind + "List"))
	var opts []client.ListOption
	if q.Namespace != "" {
		opts = append(opts, client.InNamespace(q.Namespace))
	}
	if len(q.Labels) > 0 {
		opts = append(opts, q.Labels)
	}
	if len(q.Fields) > 0 {
		opts = append(opts, q.Fields)
	}
	if limit := c.GetLimit(); limit > 0 {
		opts = append(opts, client.Limit(int64(limit)))
	}
	if err := s.c.List(ctx, list, opts...); err != nil {
		return err
	}
	defer func() { // Handle reflect panics.
		if r := recover(); r != nil && err == nil {
			err = fmt.Errorf("invalid list object: %T", list)
		}
	}()
	for i := range list.Items {
		result.Append(FromUnstructured(&list.Items[i]))
	}
	return nil
}

func ToUnstructured(o Object) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: o}
}

func FromUnstructured(u *unstructured.Unstructured) Object {
	return Object(u.Object)
}

// stripUnused removes object content that korrel8r never reads, to reduce the memory
// retained by a traversal. metadata.managedFields is around half of the decoded size of
// a typical resource, and no rule, template function or API response field uses it.
// The object is modified in place and returned.
func stripUnused(o Object) Object {
	if m, ok := o["metadata"].(map[string]any); ok {
		delete(m, "managedFields")
	}
	return o
}

func ToStructured(o Object, target any) error {
	return runtime.DefaultUnstructuredConverter.FromUnstructured(o, target)
}

func AsStructured[T any](o Object) (*T, error) {
	var target T
	err := ToStructured(o, &target)
	return &target, err
}

func FromStructured(source any) (Object, error) {
	return runtime.DefaultUnstructuredConverter.ToUnstructured(source)
}

// defaultResources are always known as k8s classes.
// Additional resources can be loaded on creation of a k8s.Store.
var defaultResources = []*metav1.APIResourceList{
	{GroupVersion: "v1", APIResources: []metav1.APIResource{
		{Namespaced: true, Kind: "Binding"},
		{Namespaced: false, Kind: "ComponentStatus"},
		{Namespaced: true, Kind: "ConfigMap"},
		{Namespaced: true, Kind: "Endpoints"},
		{Namespaced: true, Kind: "Event"},
		{Namespaced: true, Kind: "LimitRange"},
		{Namespaced: false, Kind: "Namespace"},
		{Namespaced: false, Kind: "Node"},
		{Namespaced: true, Kind: "PersistentVolumeClaim"},
		{Namespaced: false, Kind: "PersistentVolume"},
		{Namespaced: true, Kind: "Pod"},
		{Namespaced: true, Kind: "PodTemplate"},
		{Namespaced: true, Kind: "ReplicationController"},
		{Namespaced: true, Kind: "ResourceQuota"},
		{Namespaced: true, Kind: "Secret"},
		{Namespaced: true, Kind: "ServiceAccount"},
		{Namespaced: true, Kind: "Service"},
	}},
	{GroupVersion: "apps/v1", APIResources: []metav1.APIResource{
		{Namespaced: true, Kind: "ControllerRevision"},
		{Namespaced: true, Kind: "DaemonSet"},
		{Namespaced: true, Kind: "Deployment"},
		{Namespaced: true, Kind: "ReplicaSet"},
		{Namespaced: true, Kind: "StatefulSet"},
	}},
	{GroupVersion: "batch/v1", APIResources: []metav1.APIResource{
		{Namespaced: true, Kind: "CronJob"},
		{Namespaced: true, Kind: "Job"},
	}},
	{GroupVersion: "policy/v1", APIResources: []metav1.APIResource{
		{Namespaced: true, Kind: "PodDisruptionBudget"},
	}},
	{GroupVersion: "events.k8s.io/v1", APIResources: []metav1.APIResource{
		{Namespaced: true, Kind: "Event"},
	}},
	{GroupVersion: "storage.k8s.io/v1", APIResources: []metav1.APIResource{
		{Namespaced: false, Kind: "VolumeSnapshotClass"},
		{Namespaced: false, Kind: "VolumeSnapshotContent"},
		{Namespaced: true, Kind: "VolumeSnapshot"},
		{Namespaced: false, Kind: "CSIDriver"},
		{Namespaced: false, Kind: "CSINode"},
		{Namespaced: true, Kind: "CSIStorageCapacity"},
		{Namespaced: false, Kind: "StorageClass"},
		{Namespaced: false, Kind: "VolumeAttachment"},
	}},
}
