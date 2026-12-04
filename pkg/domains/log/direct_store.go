// Copyright: This file is part of korrel8r, released under https://github.com/korrel8r/korrel8r/blob/main/LICENSE

package log

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/korrel8r/korrel8r/pkg/domains/k8s"
	"github.com/korrel8r/korrel8r/pkg/korrel8r"
	"github.com/korrel8r/korrel8r/pkg/korrel8r/impl"
	"github.com/korrel8r/korrel8r/pkg/result"
	"golang.org/x/sync/errgroup"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

type directStore struct {
	*impl.Store
	K8sStore  *k8s.Store
	Clientset kubernetes.Interface // Access to extended pod API with logs.
}

func newDirectStore(k8sStore *k8s.Store) (*directStore, error) {
	clientset, err := kubernetes.NewForConfig(k8sStore.Config())
	if err != nil {
		return nil, err
	}
	return &directStore{Store: impl.NewStore(Domain), K8sStore: k8sStore, Clientset: clientset}, nil
}

func (s *directStore) Get(ctx context.Context, query korrel8r.Query, constraint *korrel8r.Constraint, logResult korrel8r.Appender) (err error) {
	defer func() {
		if errors.IsNotFound(err) {
			err = nil // Finding nothing is not an error
		}
	}()
	// Type assertion errors are not store errors, treat as "not found".
	q, ok := query.(*Query)
	if !ok {
		return nil
	}
	if q.direct == nil {
		return fmt.Errorf("direct log store cannot execute Loki query: %v", query)
	}
	group, ctx := errgroup.WithContext(ctx)

	// Get pods for the query
	var podClass = k8s.Domain.Class("Pod").(k8s.Class)
	podQuery := k8s.NewQuery(podClass, q.direct.Selector)
	pods := result.NewList()
	if err := s.K8sStore.Get(ctx, podQuery, constraint, pods); err != nil {
		return err
	}

	// Collect logs
	count := &atomic.Int64{}
	out := make(chan Object)
	done := make(chan struct{})

	go func() {
		for log := range out {
			logResult.Append(log)
		}
		close(done)
	}()

	// Read log streams for each container in each pod, push log records to channel.
	for _, o := range pods.List() {
		ko, _ := o.(k8s.Object)
		pod, err := k8s.AsStructured[corev1.Pod](ko)
		if err != nil {
			return err
		}
		var limit *int64
		if constraint.GetLimit() > 0 {
			limit = new(int64(constraint.GetLimit()))
		}
		for _, c := range pod.Spec.Containers {
			if !q.direct.IsContainerSelected(c.Name) {
				continue
			}
			opts := &corev1.PodLogOptions{
				Container:  c.Name,
				Timestamps: true,
				TailLines:  limit, // No more than limit for each container.
			}
			if start := constraint.GetStart(); !start.IsZero() {
				opts.SinceTime = &metav1.Time{Time: *constraint.Start}
			}
			group.Go(func() error {
				stream, err := s.Clientset.CoreV1().Pods(pod.GetNamespace()).GetLogs(pod.GetName(), opts).Stream(ctx)
				if err != nil {
					return err
				}
				attrs := Object{ // Common attributes
					AttrK8sPodName:              pod.GetName(),
					AttrK8sNamespaceName:        pod.GetNamespace(),
					AttrK8sContainerName:        c.Name,
					AttrKubernetesPodName:       pod.GetName(),
					AttrKubernetesNamespaceName: pod.GetNamespace(),
					AttrKubernetesContainerName: c.Name,
				}
				// Treat a failure as a "not found" condition, not an error.
				// Don't fail the entire k8s store for a local pod problem.
				_ = s.readPodLogs(ctx, stream, out, attrs, constraint, count)
				return nil
			})
		}
	}
	err = group.Wait()
	close(out)
	<-done
	return err
}

func (s *directStore) readPodLogs(ctx context.Context, stream io.ReadCloser, out chan<- Object, attrs Object, constraint *korrel8r.Constraint, count *atomic.Int64) (err error) {
	// Arrange to close the stream when the context is done.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = stream.Close()
		case <-done:
		}
	}()

	// Scan the log lines, create log.Object
	scanner := bufio.NewScanner(stream)
	for scanner.Scan() {
		line := scanner.Text()
		o := maps.Clone(attrs)
		o[AttrBody] = line

		// Check timestamp
		ts, msg, _ := strings.Cut(line, " ")
		if msg != "" {
			if timestamp, terr := time.Parse(time.RFC3339Nano, ts); terr == nil {
				o[AttrBody] = msg
				o[AttrObservedTimestamp] = ts // Already in RFC3339 format
				n := constraint.CompareTime(timestamp)
				if n < 0 { // Before time range, ignore this line
					continue
				} else if n > 0 { // After time range, stop now.
					return nil
				}
			}
		}
		// Check overall limit for all containers/pods
		limit := int64(constraint.GetLimit())
		if limit > 0 && count.Add(1) > limit {
			return
		}
		out <- o
	}
	return scanner.Err()
}

type ContainerSelector struct {
	k8s.Selector
	// Containers is a list of container names to be included in the result.
	// Empty or missing means all containers are included.
	Containers []string `json:"containers,omitempty"`
}

func (s ContainerSelector) IsContainerSelected(container string) bool {
	return len(s.Containers) == 0 || slices.Index(s.Containers, container) >= 0
}

// dialectFormat describes how a Dialect translates a selector to LogQL.
type dialectFormat struct {
	namespace, pod, container string // Stream label names.
	json                      bool   // Add a "|json" stage to parse JSON log bodies.
	podLabel                  string // Format for one pod label filter with arguments (safe key, value).
}

var dialectFormats = map[Dialect]dialectFormat{
	ViaQ: {"kubernetes_namespace_name", "kubernetes_pod_name", "kubernetes_container_name", true,
		`|kubernetes_labels_%[1]v=%[2]q`},
	OTEL: {"k8s_namespace_name", "k8s_pod_name", "k8s_container_name", false,
		`|k8s_pod_labels_%[1]v=%[2]q`},
	// Both: OTEL stream labels find all logs, pod labels are matched in either form.
	Both: {"k8s_namespace_name", "k8s_pod_name", "k8s_container_name", true,
		`|k8s_pod_labels_%[1]v=%[2]q or kubernetes_labels_%[1]v=%[2]q`},
}

// LogQL returns a LogQL query for the selector, in the format of a Loki store Dialect.
//
// Pod labels are not stream labels. ViaQ logs have them in the JSON body as "kubernetes_labels_<key>",
// OTEL logs have them as structured metadata "k8s_pod_labels_<key>", which must be matched before any parser.
//
//	ViaQ: {kubernetes_namespace_name="ns"}|json|kubernetes_labels_app="foo"
//	OTEL: {k8s_namespace_name="ns"}|k8s_pod_labels_app="foo"
//	Both: {k8s_namespace_name="ns"}|json|k8s_pod_labels_app="foo" or kubernetes_labels_app="foo"
//
// Note: parentheses around the "or" filter are valid in Loki itself, but the LokiStack
// (Observatorium) gateway LogQL parser rejects them, so use the unparenthesized form.
func (p *ContainerSelector) LogQL(d Dialect) string {
	f := dialectFormats[d]
	var matchers []string
	add := func(k, op, v string) {
		if v != "" {
			matchers = append(matchers, fmt.Sprintf("%v%v%q", k, op, v))
		}
	}
	add(f.namespace, "=", p.Namespace)
	add(f.pod, "=", p.Name)
	add(f.container, "=~", strings.Join(p.Containers, "|"))
	if len(matchers) == 0 { // A stream selector needs at least one non-empty matcher.
		matchers = append(matchers, f.namespace+`=~".+"`)
	}
	w := &strings.Builder{}
	w.WriteString("{" + strings.Join(matchers, ",") + "}")
	if f.json {
		w.WriteString("|json")
	}
	for _, label := range slices.Sorted(maps.Keys(p.Labels)) {
		fmt.Fprintf(w, f.podLabel, SafeLabel(label), p.Labels[label])
	}
	return w.String()
}
