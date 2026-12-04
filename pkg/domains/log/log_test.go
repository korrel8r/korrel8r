// Copyright: This file is part of korrel8r, released under https://github.com/korrel8r/korrel8r/blob/main/LICENSE

package log

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/korrel8r/korrel8r/internal/pkg/loki"
	"github.com/korrel8r/korrel8r/internal/pkg/text"
	"github.com/korrel8r/korrel8r/pkg/domains/k8s"
	"github.com/stretchr/testify/assert"
)

func TestDomain(t *testing.T) {
	t.Run("Domain name", func(t *testing.T) {
		assert.Equal(t, "log", Domain.Name())
	})

	t.Run("Domain description", func(t *testing.T) {
		description := Domain.Description()
		want := "application, infrastructure, and audit logs."
		assert.Equal(t, want, text.Summary(description))
		assert.Contains(t, description, want)
	})

	t.Run("Domain classes", func(t *testing.T) {
		assert.ElementsMatch(t, []Class{Application, Infrastructure, Audit}, Domain.Classes())
		for _, c := range Domain.Classes() {
			assert.Equal(t, c, Domain.Class(c.Name()))
		}
	})
}

func TestDomainQuery(t *testing.T) {
	d := &domain{Domain.Domain}

	t.Run("Valid query", func(t *testing.T) {
		query, err := d.Query("log:application:{}")
		assert.NoError(t, err)
		assert.NotNil(t, query)
	})

	t.Run("Invalid query", func(t *testing.T) {
		query, err := d.Query("invalid")
		assert.Error(t, err)
		assert.Nil(t, query)
	})
}

func TestClass(t *testing.T) {
	tests := []struct {
		name     string
		class    Class
		expected string
	}{
		{"Application", Application, Application.Name()},
		{"Infrastructure", Infrastructure, Infrastructure.Name()},
		{"Audit", Audit, Audit.Name()},
		{"Custom", Class("custom"), "custom"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Run("Domain", func(t *testing.T) {
				assert.Equal(t, Domain, tt.class.Domain())
			})

			t.Run("Name", func(t *testing.T) {
				assert.Equal(t, tt.expected, tt.class.Name())
			})

			t.Run("String", func(t *testing.T) {
				expected := "log:" + tt.expected
				assert.Equal(t, expected, tt.class.String())
			})
		})
	}
}

func TestClassUnmarshal(t *testing.T) {
	class := Application

	t.Run("Valid JSON", func(t *testing.T) {
		data := `{"body": "test message", "timestamp": "2023-01-01T00:00:00Z"}`
		obj, err := class.Unmarshal([]byte(data))
		assert.NoError(t, err)
		assert.NotNil(t, obj)

		logObj, ok := obj.(Object)
		assert.True(t, ok)
		assert.Equal(t, "test message", logObj["body"])
		assert.Equal(t, "2023-01-01T00:00:00Z", logObj["timestamp"])
	})

	t.Run("Invalid JSON", func(t *testing.T) {
		data := `invalid json`
		obj, err := class.Unmarshal([]byte(data))
		assert.Error(t, err)
		assert.Nil(t, obj)
	})
}

func TestClassPreview(t *testing.T) {
	class := Application

	t.Run("Valid Object", func(t *testing.T) {
		obj := Object{
			AttrBody: "test log message",
		}
		preview := class.Preview(obj)
		assert.Equal(t, "test log message", preview)
	})

	t.Run("Object without body", func(t *testing.T) {
		obj := Object{
			"timestamp": "2023-01-01T00:00:00Z",
		}
		preview := class.Preview(obj)
		assert.Equal(t, "", preview)
	})

	t.Run("Non-Object", func(t *testing.T) {
		preview := class.Preview("not an object")
		assert.Equal(t, "", preview)
	})

	t.Run("Nil object", func(t *testing.T) {
		preview := class.Preview(nil)
		assert.Equal(t, "", preview)
	})
}

func TestNewObject(t *testing.T) {
	testTime := time.Now()

	t.Run("Complete loki log", func(t *testing.T) {
		lokiLog := &loki.Log{
			Time: testTime,
			Body: "test log body",
			Labels: map[string]string{
				"app":       "test-app",
				"namespace": "default",
			},
			Metadata: map[string]string{
				"source": "container",
				"level":  "info",
			},
		}

		obj := newObject(lokiLog)

		assert.Equal(t, "test log body", obj[AttrBody])
		assert.Equal(t, "test-app", obj["app"])
		assert.Equal(t, "default", obj["namespace"])
		assert.Equal(t, "container", obj["source"])
		assert.Equal(t, "info", obj["level"])
	})

	t.Run("With _timestamp field", func(t *testing.T) {
		lokiLog := &loki.Log{
			Time: testTime,
			Body: "test log body",
			Metadata: map[string]string{
				Attr_Timestamp: "2023-01-01T00:00:00Z",
			},
		}

		obj := newObject(lokiLog)

		assert.Equal(t, "2023-01-01T00:00:00Z", obj[AttrTimestamp])
		assert.Equal(t, "2023-01-01T00:00:00Z", obj[Attr_Timestamp])
	})
}

func BenchmarkNewObject(b *testing.B) {
	entry := &loki.Log{
		Time: time.Unix(0, 1672574400123456789),
		Body: "test log body",
		Labels: map[string]string{
			"app": "test-app", "namespace": "default", "stream": "stdout",
		},
		Metadata: map[string]string{
			"source": "container", "level": "info", Attr_Timestamp: "2023-01-01T00:00:00Z",
		},
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = newObject(entry)
	}
}

func TestQuery(t *testing.T) {
	t.Run("LogQL query", func(t *testing.T) {
		class := Application
		logQL := `{app="test"}`

		query := &Query{
			class: class,
			logQL: logQL,
		}

		assert.Equal(t, class, query.Class())
		assert.Equal(t, logQL, query.Data())
		assert.Contains(t, query.String(), "log:application")
	})

	t.Run("Direct query without logQL falls back to JSON", func(t *testing.T) {
		class := Infrastructure
		containerSelector := &ContainerSelector{
			Selector: k8s.Selector{
				Name:      "test-pod",
				Namespace: "default",
			},
			Containers: []string{"app", "sidecar"},
		}

		query := &Query{
			class:  class,
			direct: containerSelector,
		}

		assert.Equal(t, class, query.Class())
		data := query.Data()
		var selector ContainerSelector
		err := json.Unmarshal([]byte(data), &selector)
		assert.NoError(t, err)
		assert.Equal(t, "test-pod", selector.Name)
		assert.Equal(t, "default", selector.Namespace)
		assert.ElementsMatch(t, []string{"app", "sidecar"}, selector.Containers)
	})
}

func TestNewQuery(t *testing.T) {
	t.Run("Valid LogQL query", func(t *testing.T) {
		queryStr := "log:application:{app=\"test\"}"

		query, err := NewQuery(queryStr)
		assert.NoError(t, err)
		assert.NotNil(t, query)
		assert.Equal(t, Application, query.class)
		assert.Equal(t, `{app="test"}`, query.logQL)
		assert.Nil(t, query.direct)
	})

	t.Run("Valid direct query with JSON selector", func(t *testing.T) {
		selector := ContainerSelector{
			Selector: k8s.Selector{
				Name:      "test-pod",
				Namespace: "default",
			},
			Containers: []string{"app"},
		}
		selectorJSON, _ := json.Marshal(selector)
		queryStr := "log:infrastructure:" + string(selectorJSON)

		query, err := NewQuery(queryStr)
		assert.NoError(t, err)
		assert.NotNil(t, query)
		assert.Equal(t, Infrastructure, query.class)
		assert.NotNil(t, query.direct)
		assert.Equal(t, "test-pod", query.direct.Name)
		assert.Equal(t, "default", query.direct.Namespace)
		assert.ElementsMatch(t, []string{"app"}, query.direct.Containers)
	})

	t.Run("Invalid query format", func(t *testing.T) {
		queryStr := "invalid:format"

		query, err := NewQuery(queryStr)
		assert.Error(t, err)
		assert.Nil(t, query)
	})

	t.Run("Invalid class", func(t *testing.T) {
		queryStr := "log:invalid:{}"

		query, err := NewQuery(queryStr)
		assert.Error(t, err)
		assert.Nil(t, query)
	})
}

func TestContainerSelector_LogQL(t *testing.T) {
	full := ContainerSelector{
		Selector: k8s.Selector{
			Namespace: "ns", Name: "p",
			Labels: map[string]string{"app": "foo"},
		},
		Containers: []string{"a", "b"},
	}
	unsafe := ContainerSelector{Selector: k8s.Selector{Namespace: "ns", Labels: map[string]string{"app.kubernetes.io/name": "x"}}}
	two := ContainerSelector{Selector: k8s.Selector{Namespace: "ns", Labels: map[string]string{"b": "2", "a": "1"}}}
	labelsOnly := ContainerSelector{Selector: k8s.Selector{Labels: map[string]string{"app": "foo"}}}
	for _, x := range []struct {
		name     string
		sel      ContainerSelector
		dialect  Dialect
		expected string
	}{
		// ViaQ: stream labels, JSON body, pod labels in the body.
		{"viaq full", full, ViaQ,
			`{kubernetes_namespace_name="ns",kubernetes_pod_name="p",kubernetes_container_name=~"a|b"}|json|kubernetes_labels_app="foo"`},
		{"viaq unsafe label keys", unsafe, ViaQ, `{kubernetes_namespace_name="ns"}|json|kubernetes_labels_app_kubernetes_io_name="x"`},
		{"viaq labels sorted", two, ViaQ, `{kubernetes_namespace_name="ns"}|json|kubernetes_labels_a="1"|kubernetes_labels_b="2"`},
		{"viaq labels only", labelsOnly, ViaQ, `{kubernetes_namespace_name=~".+"}|json|kubernetes_labels_app="foo"`},
		{"viaq empty", ContainerSelector{}, ViaQ, `{kubernetes_namespace_name=~".+"}|json`},

		// OTEL: stream labels, no parser, pod labels are structured metadata.
		{"otel full", full, OTEL,
			`{k8s_namespace_name="ns",k8s_pod_name="p",k8s_container_name=~"a|b"}|k8s_pod_labels_app="foo"`},
		{"otel unsafe label keys", unsafe, OTEL, `{k8s_namespace_name="ns"}|k8s_pod_labels_app_kubernetes_io_name="x"`},
		{"otel labels sorted", two, OTEL, `{k8s_namespace_name="ns"}|k8s_pod_labels_a="1"|k8s_pod_labels_b="2"`},
		{"otel labels only", labelsOnly, OTEL, `{k8s_namespace_name=~".+"}|k8s_pod_labels_app="foo"`},
		{"otel empty", ContainerSelector{}, OTEL, `{k8s_namespace_name=~".+"}`},
		{"otel containers only", ContainerSelector{Containers: []string{"web", "db"}}, OTEL, `{k8s_container_name=~"web|db"}`},

		// Both: OTEL stream labels, JSON body parsed, pod labels in either form.
		{"both full", full, Both,
			`{k8s_namespace_name="ns",k8s_pod_name="p",k8s_container_name=~"a|b"}|json|k8s_pod_labels_app="foo" or kubernetes_labels_app="foo"`},
		{"both unsafe label keys", unsafe, Both,
			`{k8s_namespace_name="ns"}|json|k8s_pod_labels_app_kubernetes_io_name="x" or kubernetes_labels_app_kubernetes_io_name="x"`},
		{"both labels sorted, one stage each", two, Both,
			`{k8s_namespace_name="ns"}|json|k8s_pod_labels_a="1" or kubernetes_labels_a="1"|k8s_pod_labels_b="2" or kubernetes_labels_b="2"`},
		{"both labels only", labelsOnly, Both, `{k8s_namespace_name=~".+"}|json|k8s_pod_labels_app="foo" or kubernetes_labels_app="foo"`},
		{"both empty", ContainerSelector{}, Both, `{k8s_namespace_name=~".+"}|json`},
	} {
		t.Run(x.name, func(t *testing.T) {
			assert.Equal(t, x.expected, x.sel.LogQL(x.dialect))
		})
	}
}

func TestContainerSelector_IsContainerSelected(t *testing.T) {
	tests := []struct {
		name      string
		selector  ContainerSelector
		container string
		expected  bool
	}{
		{
			name:      "Empty containers list - any container selected",
			selector:  ContainerSelector{},
			container: "any-container",
			expected:  true,
		},
		{
			name: "Container in list",
			selector: ContainerSelector{
				Containers: []string{"app", "sidecar"},
			},
			container: "app",
			expected:  true,
		},
		{
			name: "Container not in list",
			selector: ContainerSelector{
				Containers: []string{"app", "sidecar"},
			},
			container: "unknown",
			expected:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.selector.IsContainerSelected(tt.container)
			assert.Equal(t, tt.expected, result)
		})
	}
}
