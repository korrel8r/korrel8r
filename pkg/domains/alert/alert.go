// Copyright: This file is part of korrel8r, released under https://github.com/korrel8r/korrel8r/blob/main/LICENSE

package alert

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/korrel8r/korrel8r/internal/pkg/json"
	"github.com/korrel8r/korrel8r/internal/pkg/logging"
	"github.com/korrel8r/korrel8r/internal/pkg/prometheus"
	"github.com/korrel8r/korrel8r/internal/pkg/yaml"
	"github.com/korrel8r/korrel8r/pkg/config"
	"github.com/korrel8r/korrel8r/pkg/domains/k8s"
	"github.com/korrel8r/korrel8r/pkg/korrel8r"
	"github.com/korrel8r/korrel8r/pkg/korrel8r/impl"
	"github.com/korrel8r/korrel8r/pkg/unique"
	"github.com/prometheus/client_golang/api"
	v1 "github.com/prometheus/client_golang/api/prometheus/v1"
	"github.com/prometheus/common/model"
	k8sclient "sigs.k8s.io/controller-runtime/pkg/client"
)

var log = logging.Log()

var _ = impl.AssertDomainTypes(Domain, Object{}, Class{}, &Query{}, &Store{})

//go:embed doc.md
var description string

var Domain = domain{Domain: impl.NewDomain("alert", description, Class{})}

type domain struct{ *impl.Domain }

func (d domain) Query(s string) (korrel8r.Query, error) {
	var query []map[string]string
	_, qs, err := impl.ParseQuery(d, s)
	if err != nil {
		return nil, err
	}

	var simpleQuery map[string]string
	err = impl.Unmarshal([]byte(qs), &simpleQuery)
	if err == nil {
		query = []map[string]string{simpleQuery}
	} else {
		// Try more complex variant of the query, accepting list of maps.
		err = impl.Unmarshal([]byte(qs), &query)
		if err != nil {
			return nil, err
		}
	}

	return &Query{Qs: qs, Parsed: query}, nil
}

const (
	StoreKeyMetrics      = "metrics"
	StoreKeyAlertmanager = "alertmanager"
	StoreKeyLokiRuler    = "lokiRuler"
)

func (domain) Store(s any) (korrel8r.Store, error) {
	cs, err := impl.TypeAssert[config.Store](s)
	if err != nil {
		return nil, err
	}
	metrics, alertmanager, lokiRuler := cs[StoreKeyMetrics], cs[StoreKeyAlertmanager], cs[StoreKeyLokiRuler]
	metricsURL, err := url.Parse(metrics)
	if err != nil {
		return nil, err
	}
	alertmanagerURL, err := url.Parse(alertmanager)
	if err != nil {
		return nil, err
	}
	lokiRulerURL, err := url.Parse(lokiRuler)
	if err != nil {
		return nil, err
	}
	hc, err := k8s.NewHTTPClient(cs)
	if err != nil {
		return nil, err
	}
	return NewStore(alertmanagerURL, metricsURL, lokiRulerURL, hc)
}

// Class is represents any Prometheus alert. There is only a single class, named "alert".
type Class struct{}

func (c Class) Domain() korrel8r.Domain                     { return Domain }
func (c Class) Name() string                                { return "alert" }
func (c Class) String() string                              { return korrel8r.ClassString(c) }
func (c Class) Unmarshal(b []byte) (korrel8r.Object, error) { return impl.UnmarshalAs[*Object](b) }
func (c Class) ID(o korrel8r.Object) any {
	if o, ok := o.(*Object); ok {
		return o.Fingerprint
	}
	return nil
}

func (c Class) Preview(o korrel8r.Object) string {
	if o, ok := o.(*Object); ok {
		return o.Labels["alertname"]
	}
	return ""
}

// Object contains alert data, passed as *Object when used as a korrel8r.Object.
type Object struct {
	// Common fields.
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	Status      string            `json:"status"` // inactive|pending|firing|suppressed
	StartsAt    time.Time         `json:"startsAt"`

	// Prometheus fields.
	Value       string `json:"value"`
	Expression  string `json:"expression"`
	Fingerprint string `json:"fingerprint"`

	// Alertmanager fields.
	EndsAt       time.Time  `json:"endsAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
	Receivers    []Receiver `json:"receivers"`
	InhibitedBy  []string   `json:"inhibitedBy"`
	SilencedBy   []string   `json:"silencedBy"`
	GeneratorURL string     `json:"generatorURL"`
}

// Receiver is a named receiver, part of Object.
type Receiver struct {
	Name string `json:"name"`
}

// Query is a map of label name:value pairs for matching alerts, serialized as JSON.
type Query struct {
	Qs     string
	Parsed []map[string]string
}

func (q *Query) Class() korrel8r.Class { return Class{} }
func (q *Query) Data() string          { return q.Qs }
func (q *Query) String() string        { return korrel8r.QueryString(q) }

// Store is a client of Prometheus, AlertManager, and Loki Ruler.
type Store struct {
	alertmanagerAPI        *alertmanagerClient
	prometheusAPI          v1.API
	prometheusURL          *url.URL         // Original URL from configuration
	prometheusConfigPort   string           // Port from configuration (e.g., "9091")
	alertmanagerURL        *url.URL         // Original Alertmanager URL from configuration
	alertmanagerConfigPort string           // Alertmanager port from configuration (e.g., "9094")
	lokiRulerURL           *url.URL         // Loki Ruler URL from configuration
	httpClient             *http.Client     // HTTP client for recreating prometheus client
	k8sClient              k8sclient.Client // For RBAC permission checks
	*impl.Store
}

// NewStore creates a new store client for Prometheus, Alertmanager, and Loki Ruler.
func NewStore(alertmanagerURL *url.URL, prometheusURL *url.URL, lokiRulerURL *url.URL, hc *http.Client) (*Store, error) {
	alertmanagerAPI, err := newAlertmanagerClient(alertmanagerURL, hc)
	if err != nil {
		return nil, err
	}

	prometheusAPI, err := newPrometheusClient(prometheusURL, hc)
	if err != nil {
		return nil, err
	}

	// Get k8s client for RBAC checks
	k8sClient, err := k8s.NewClient(nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get k8s client: %w", err)
	}

	return &Store{
		alertmanagerAPI:        alertmanagerAPI,
		prometheusAPI:          prometheusAPI,
		prometheusURL:          prometheusURL,
		prometheusConfigPort:   prometheusURL.Port(),
		alertmanagerURL:        alertmanagerURL,
		alertmanagerConfigPort: alertmanagerURL.Port(),
		lokiRulerURL:           lokiRulerURL,
		httpClient:             hc,
		k8sClient:              k8sClient,
		Store:                  impl.NewStore(Domain),
	}, nil
}

// alertmanagerBasePath is the base path of the Alertmanager v2 API.
const alertmanagerBasePath = "/api/v2"

// alertmanagerGetAlertsTimeout matches the default timeout of generated Alertmanager API clients.
const alertmanagerGetAlertsTimeout = 30 * time.Second

// alertmanagerClient is a minimal client for the single Alertmanager endpoint we use,
// GET /api/v2/alerts.
//
// This is deliberately hand-written rather than using the generated client from
// github.com/prometheus/alertmanager. That module pulls in the whole go-openapi
// runtime (and Alertmanager's own server-side dependency tree) for what amounts to
// one HTTP GET returning a JSON array, which dominated korrel8r's dependency graph
// and binary size. Keep this type small: if more of the Alertmanager API is ever
// needed, weigh adding endpoints here against reintroducing that dependency.
type alertmanagerClient struct {
	url *url.URL
	hc  *http.Client
}

// amAlert is the subset of the Alertmanager gettableAlert schema that we consume.
type amAlert struct {
	Labels       map[string]string `json:"labels"`
	Annotations  map[string]string `json:"annotations"`
	StartsAt     time.Time         `json:"startsAt"`
	EndsAt       time.Time         `json:"endsAt"`
	GeneratorURL string            `json:"generatorURL"`
	Receivers    []struct {
		Name string `json:"name"`
	} `json:"receivers"`
	Status struct {
		State       string   `json:"state"`
		SilencedBy  []string `json:"silencedBy"`
		InhibitedBy []string `json:"inhibitedBy"`
	} `json:"status"`
}

// getAlerts calls GET /api/v2/alerts with the given label filters.
// Boolean parameters (active, silenced, inhibited, unprocessed) are omitted so the
// Alertmanager server applies its own defaults, as the generated client did.
func (c *alertmanagerClient) getAlerts(ctx context.Context, filters []string) ([]amAlert, error) {
	ctx, cancel := context.WithTimeout(ctx, alertmanagerGetAlertsTimeout)
	defer cancel()

	u := c.url.JoinPath("alerts")
	q := u.Query()
	for _, f := range filters {
		q.Add("filter", f)
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("alert: GET Alertmanager alerts failed: %w: %v", err, u)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("alert: GET Alertmanager alerts failed: %w: %v", err, u)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("alert: GET Alertmanager alerts failed: %v: %v: %v", resp.Status, u, strings.TrimSpace(string(body)))
	}
	var alerts []amAlert
	if err := json.NewDecoder(resp.Body).Decode(&alerts); err != nil {
		return nil, fmt.Errorf("alert: decoding Alertmanager alerts failed: %w: %v", err, u)
	}
	return alerts, nil
}

func newAlertmanagerClient(u *url.URL, hc *http.Client) (*alertmanagerClient, error) {
	// Append the "/api/v2" path if not already present.
	path, err := url.JoinPath(strings.TrimSuffix(u.Path, alertmanagerBasePath), alertmanagerBasePath)
	if err != nil {
		return nil, err
	}
	u.Path = path

	return &alertmanagerClient{url: u, hc: hc}, nil
}

func newPrometheusClient(u *url.URL, hc *http.Client) (v1.API, error) {
	client, err := api.NewClient(api.Config{
		Address: u.String(),
		Client:  hc,
	})
	if err != nil {
		return nil, err
	}

	return v1.NewAPI(client), nil
}

func (*Store) Domain() korrel8r.Domain { return Domain }

// getLokiRulesForTenant queries the Loki Ruler API for a specific tenant.
func (s *Store) getLokiRulesForTenant(ctx context.Context, tenant string, namespaces unique.Set[string]) (v1.RulesResult, error) {
	// Build Loki Ruler URL with tenant
	// LokiStack multi-tenant pattern: /api/logs/v1/{tenant}/loki/api/v1/rules
	rulesURL := s.lokiRulerURL.JoinPath("/api/logs/v1", tenant, "/loki/api/v1/rules")

	// Add namespace query parameters if we have any
	if len(namespaces) > 0 {
		queryParams := rulesURL.Query()
		// Loki Ruler uses kubernetes_namespace_name parameter, not namespace
		for ns := range namespaces {
			queryParams.Add("kubernetes_namespace_name", ns)
		}
		rulesURL.RawQuery = queryParams.Encode()
	}

	log.V(5).Info("querying Loki Ruler API", "url", rulesURL.String(), "tenant", tenant)

	// Make HTTP request
	req, err := http.NewRequestWithContext(ctx, "GET", rulesURL.String(), nil)
	if err != nil {
		return v1.RulesResult{}, fmt.Errorf("alert: GET Loki rules failed: %w: %v", err, rulesURL)
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return v1.RulesResult{}, fmt.Errorf("alert: GET Loki rules failed: %w: %v", err, rulesURL)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		log.V(5).Info("Loki ruler request returned non-OK status", "status", resp.StatusCode, "url", rulesURL.String())
		return v1.RulesResult{}, fmt.Errorf("loki ruler request returned status %d", resp.StatusCode)
	}

	// Parse response - Loki Ruler returns YAML format (different from Prometheus JSON)
	// Response structure: map[filename.yaml][]RuleGroup
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return v1.RulesResult{}, fmt.Errorf("failed to read Loki rules response: %w", err)
	}

	// Parse YAML response
	var rulesMap map[string][]v1.RuleGroup
	if err := yaml.Unmarshal(body, &rulesMap); err != nil {
		return v1.RulesResult{}, fmt.Errorf("failed to unmarshal Loki rules YAML: %w", err)
	}

	// Flatten all rule groups from all files into a single result
	var result v1.RulesResult
	for _, groups := range rulesMap {
		result.Groups = append(result.Groups, groups...)
	}

	return result, nil
}

// getLokiRules queries the Loki Ruler API for alerting rules across all tenants.
// If lokiRulerURL is empty, returns an empty result without error.
func (s *Store) getLokiRules(ctx context.Context, namespaces unique.Set[string]) (v1.RulesResult, error) {
	// If no Loki Ruler URL configured, return empty result
	if s.lokiRulerURL == nil || s.lokiRulerURL.String() == "" {
		return v1.RulesResult{}, nil
	}

	// Query all standard Loki tenants: application, infrastructure, audit
	tenants := []string{"application", "infrastructure", "audit"}
	var combinedResult v1.RulesResult

	for _, tenant := range tenants {
		result, err := s.getLokiRulesForTenant(ctx, tenant, namespaces)
		if err != nil {
			// Log error but continue with other tenants
			log.V(5).Info("failed to query Loki ruler for tenant", "tenant", tenant, "error", err)
			continue
		}
		// Merge results
		combinedResult.Groups = append(combinedResult.Groups, result.Groups...)
	}

	return combinedResult, nil
}

// alertmanagerAPIForAccess returns an Alertmanager API client with the appropriate port.
func (s *Store) alertmanagerAPIForAccess(ctx context.Context, namespaces unique.Set[string]) (*alertmanagerClient, error) {
	u := prometheus.EffectiveURL(ctx, s.alertmanagerURL, s.k8sClient)

	// If using tenancy port (9092), wrap HTTP client to inject namespace query parameters
	httpClient := s.httpClient
	if u.Port() == prometheus.NamespacedPort {
		if len(namespaces) > 0 {
			log.V(5).Info("using Alertmanager tenancy port with namespace filtering", "port", prometheus.NamespacedPort, "namespaces", namespaces)
			// Wrap the transport to inject namespace parameters
			wrappedClient := *s.httpClient // Copy the client
			baseTransport := s.httpClient.Transport
			if baseTransport == nil {
				baseTransport = http.DefaultTransport
			}
			wrappedClient.Transport = &namespaceInjectingTransport{
				base:       baseTransport,
				namespaces: namespaces,
			}
			httpClient = &wrappedClient
		} else {
			// Non-admin user querying without namespace - this will likely fail
			log.V(1).Info("namespace-scoped Alertmanager access requires namespace in query", "port", prometheus.NamespacedPort, "hint", "add namespace to alert query for non-admin access")
		}
	} else {
		log.V(5).Info("using Alertmanager configured port", "port", u.Port(), "namespaces_count", len(namespaces))
	}

	return newAlertmanagerClient(u, httpClient)
}

// namespaceInjectingTransport wraps an HTTP RoundTripper to inject namespace query parameters.
// This is required for Alertmanager port 9092 (namespace-scoped access).
type namespaceInjectingTransport struct {
	base       http.RoundTripper
	namespaces unique.Set[string]
}

func (t *namespaceInjectingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Clone the request to avoid modifying the original
	req = req.Clone(req.Context())
	// Add namespace query parameters to the request URL
	if len(t.namespaces) > 0 {
		q := req.URL.Query()
		for ns := range t.namespaces {
			q.Add("namespace", ns)
		}
		req.URL.RawQuery = q.Encode()
	}
	return t.base.RoundTrip(req)
}

func convertLabelSetToMap(m model.LabelSet) map[string]string {
	res := make(map[string]string, len(m))
	for k, v := range m {
		res[string(k)] = string(v)
	}

	return res
}

// matchesSubquery returns true if the prometheus alert matches part of korrel8r query.
//
// Labels in the query that are absent from the Prometheus alert (e.g. external labels) are ignored.
// The Rules API omits Prometheus external labels, but queries built from
// Alertmanager data (e.g. by the console) include them.
func matchesSubquery(q map[string]string, a *v1.Alert) bool {
	for k, v := range q {
		v2, ok := a.Labels[model.LabelName(k)]
		if ok && v != string(v2) {
			return false
		}
	}

	return true
}

// extractNamespacesFromQuery extracts unique namespace values from parsed alert queries.
func extractNamespacesFromQuery(q *Query) unique.Set[string] {
	namespaces := unique.Set[string]{}
	for _, subq := range q.Parsed {
		if ns := namespaceFromSubquery(subq); ns != "" {
			namespaces.Add(ns)
		}
	}
	return namespaces
}

func namespaceFromSubquery(subq map[string]string) string {
	if ns := subq["namespace"]; ns != "" {
		return ns
	}
	return subq["k8s_namespace_name"]
}

// getRulesWithNamespaceFilter queries the Rules API with namespace filtering.
// This is used for non-admin users on port 9093 which requires namespace parameters.
func (s *Store) getRulesWithNamespaceFilter(ctx context.Context, q *Query) (v1.RulesResult, error) {
	// Extract unique namespaces from all subqueries
	namespaces := extractNamespacesFromQuery(q)

	// If no namespaces found in query, return empty result
	// Port 9093 requires namespace filtering
	if len(namespaces) == 0 {
		log.V(5).Info("no namespaces found in alert query, returning empty result")
		return v1.RulesResult{}, nil
	}
	log.V(5).Info("querying rules API with namespace filter", "namespaces", namespaces)

	// Build URL with namespace query parameters
	// Non-admin: use tenancy port with namespace filtering
	rulesURL := prometheus.EffectiveURL(ctx, s.prometheusURL, s.k8sClient).JoinPath("/api/v1/rules")

	// Add namespace query parameters (required by port 9093)
	queryParams := rulesURL.Query()
	prometheus.AddNamespaceParams(queryParams, namespaces)
	rulesURL.RawQuery = queryParams.Encode()

	// Make HTTP request
	req, err := http.NewRequestWithContext(ctx, "GET", rulesURL.String(), nil)
	if err != nil {
		return v1.RulesResult{}, fmt.Errorf("alert: GET rules failed: %w: %v", err, rulesURL)
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return v1.RulesResult{}, fmt.Errorf("alert: GET rules failed: %w: %v", err, rulesURL)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		log.V(1).Info("rules request returned non-OK status", "status", resp.StatusCode, "url", rulesURL.String())
		return v1.RulesResult{}, fmt.Errorf("rules request returned status %d", resp.StatusCode)
	}

	// Parse response
	var apiResp struct {
		Status string         `json:"status"`
		Data   v1.RulesResult `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return v1.RulesResult{}, fmt.Errorf("failed to decode rules response: %w", err)
	}

	if apiResp.Status != "success" {
		return v1.RulesResult{}, fmt.Errorf("rules API returned status: %s", apiResp.Status)
	}

	return apiResp.Data, nil
}

func (s *Store) Get(ctx context.Context, query korrel8r.Query, c *korrel8r.Constraint, result korrel8r.Appender) error {
	// Type assertion errors are not store errors, treat as "not found".
	q, ok := query.(*Query)
	if !ok {
		return nil
	}

	promAPI, err := newPrometheusClient(prometheus.EffectiveURL(ctx, s.prometheusURL, s.k8sClient), s.httpClient)
	if err != nil {
		return fmt.Errorf("failed to create Prometheus client: %w", err)
	}

	// Extract namespaces from query for filtering
	namespaces := extractNamespacesFromQuery(q)

	// Query Prometheus Rules
	var prometheusRules v1.RulesResult
	if ok, _ := prometheus.CanAccessPrometheusAPI(ctx, s.k8sClient); ok {
		// Admin users: use the Rules API without namespace filtering (port 9091)
		prometheusRules, err = promAPI.Rules(ctx, nil)
		if err != nil {
			// Log at level 0 (always visible) for admin users - this is unexpected
			log.V(0).Info("failed to query Prometheus rules (admin access)", "error", err)
		}
	} else {
		// Non-admin users: use the Rules API with namespace filtering (port 9093)
		prometheusRules, err = s.getRulesWithNamespaceFilter(ctx, q)
		if err != nil {
			// Log at level 1 for non-admin users - might be expected RBAC limitation
			log.V(1).Info("failed to query Prometheus rules with namespace filter", "error", err)
		}
	}

	// Query Loki Ruler (if configured)
	var lokiRules v1.RulesResult
	if len(namespaces) == 0 {
		// Loki Ruler requires namespace for authorization - skip if not provided
		log.V(1).Info("skipping Loki Ruler query - namespace required for Loki alert authorization")
	} else {
		lokiRules, err = s.getLokiRules(ctx, namespaces)
		if err != nil {
			// Log error but don't fail - Loki Ruler is optional
			log.V(5).Info("failed to query Loki ruler", "error", err)
		}
	}

	// Merge Prometheus and Loki rules
	allRules := v1.RulesResult{
		Groups: append(prometheusRules.Groups, lokiRules.Groups...),
	}

	// Warn if no rules found from any source
	if len(allRules.Groups) == 0 {
		log.V(0).Info("no alert rules found - check Prometheus and Loki Ruler access permissions")
	}

	// Build Alertmanager client once for all subqueries
	alertmanagerAPI, amErr := s.alertmanagerAPIForAccess(ctx, namespaces)
	if amErr != nil {
		log.V(5).Info("failed to get Alertmanager API", "error", amErr)
	}

	limit := c.GetLimit()
	count := 0
	for _, subquery := range q.Parsed {
		if limit > 0 && count >= limit {
			break
		}
		alerts, err := s.getSubquery(ctx, allRules, subquery, alertmanagerAPI)
		if err != nil {
			return err
		}

		for _, a := range alerts {
			if limit > 0 && count >= limit {
				break
			}
			if c.CompareTime(a.StartsAt) <= 0 && c.CompareTime(a.EndsAt) >= 0 {
				result.Append(a)
				count++
			}
		}
	}

	return nil
}

func (s *Store) getSubquery(ctx context.Context, prometheusRules v1.RulesResult, subQuery map[string]string, alertmanagerAPI *alertmanagerClient) ([]*Object, error) {
	var alerts []*Object
	for _, rg := range prometheusRules.Groups {
		for _, r := range rg.Rules {
			ar, ok := r.(v1.AlertingRule)
			if !ok {
				continue
			}
			for _, a := range ar.Alerts {
				if matchesSubquery(subQuery, a) {
					alerts = append(alerts, &Object{
						Labels:      convertLabelSetToMap(a.Labels),
						Annotations: convertLabelSetToMap(a.Annotations),
						Status:      string(a.State),
						Value:       a.Value,
						StartsAt:    a.ActiveAt,
						Expression:  ar.Query,
						Fingerprint: a.Labels.Fingerprint().String(),
					})
				}
			}
		}
	}

	if alertmanagerAPI == nil {
		return alerts, nil
	}

	var filters []string
	for k, v := range subQuery {
		filters = append(filters, fmt.Sprintf("%v=%v", k, v))
	}

	if len(alerts) == 0 {
		// FALLBACK: Rules API returned no alerts, try Alertmanager
		log.V(5).Info("no alerts from Rules API, trying Alertmanager fallback")
		alertManagerAlerts, err := alertmanagerAPI.getAlerts(ctx, filters)
		if err != nil {
			log.V(5).Info("failed to query Alertmanager for fallback", "error", err)
			return alerts, nil
		}
		for _, ama := range alertManagerAlerts {
			matches := true
			for k, v := range subQuery {
				if ama.Labels[k] != v {
					matches = false
					break
				}
			}
			if !matches {
				continue
			}

			obj := &Object{
				Labels:      make(map[string]string, len(ama.Labels)),
				Annotations: make(map[string]string, len(ama.Annotations)),
			}
			maps.Copy(obj.Labels, ama.Labels)
			maps.Copy(obj.Annotations, ama.Annotations)
			s.augmentAlert(obj, alertManagerAlerts)
			alerts = append(alerts, obj)
		}
	} else {
		// AUGMENT: enrich Rules API alerts with Alertmanager timing data
		alertManagerAlerts, err := alertmanagerAPI.getAlerts(ctx, filters)
		if err != nil {
			log.V(5).Info("failed to augment alerts from Alertmanager", "error", err)
		} else {
			for _, pa := range alerts {
				s.augmentAlert(pa, alertManagerAlerts)
			}
		}
	}
	return alerts, nil
}

// augmentAlert augment a prometheus alert using the matching alertManager alert if there is one.
func (*Store) augmentAlert(pa *Object, alertManagerAlerts []amAlert) {
	// We can't perform an exact label comparison because alerts from
	// Alertmanager may have more labels than Prometheus alerts (due to
	// external labels for instance).
	// We consider an Alertmanager alert to be the same as a Prometheus
	// alert if the Alertmanager labels are a super-set of the Prometheus
	// labels.
	for _, ama := range alertManagerAlerts {
		for k, v := range pa.Labels {
			if ama.Labels[k] != v {
				continue
			}
			pa.StartsAt = ama.StartsAt
			pa.EndsAt = ama.EndsAt
			pa.GeneratorURL = ama.GeneratorURL
			for _, r := range ama.Receivers {
				pa.Receivers = append(pa.Receivers, Receiver{Name: r.Name})
			}
			pa.SilencedBy = ama.Status.SilencedBy
			pa.InhibitedBy = ama.Status.InhibitedBy

			if pa.Status == "" {
				pa.Status = ama.Status.State
				if pa.Status != "suppressed" {
					pa.Status = "firing"
				}
			} else if ama.Status.State == "suppressed" {
				pa.Status = ama.Status.State
			}
		}
	}
}
