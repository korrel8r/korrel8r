// Copyright: This file is part of korrel8r, released under https://github.com/korrel8r/korrel8r/blob/main/LICENSE

package alert

import (
	"testing"

	v1 "github.com/prometheus/client_golang/api/prometheus/v1"
	"github.com/prometheus/common/model"
	"github.com/stretchr/testify/assert"
)

func TestMatchesSubquery(t *testing.T) {
	a := &v1.Alert{Labels: model.LabelSet{"alertname": "Foo", "namespace": "ns"}}
	for _, x := range []struct {
		name string
		q    map[string]string
		want bool
	}{
		{"exact", map[string]string{"alertname": "Foo", "namespace": "ns"}, true},
		{"subset", map[string]string{"alertname": "Foo"}, true},
		{"value mismatch", map[string]string{"alertname": "Bar"}, false},
		{"external label ignored", map[string]string{"alertname": "Foo", "namespace": "ns", "myTestCluster": "snoflake"}, true},
		{"external label ignored, mismatch elsewhere", map[string]string{"alertname": "Bar", "myTestCluster": "snoflake"}, false},
	} {
		t.Run(x.name, func(t *testing.T) { assert.Equal(t, x.want, matchesSubquery(x.q, a)) })
	}
}
