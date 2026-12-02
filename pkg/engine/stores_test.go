// Copyright: This file is part of korrel8r, released under https://github.com/korrel8r/korrel8r/blob/main/LICENSE

package engine_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/korrel8r/korrel8r/internal/pkg/test/mock"
	"github.com/korrel8r/korrel8r/pkg/config"
	"github.com/korrel8r/korrel8r/pkg/engine"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestStoreErrorClearedOnRecovery verifies that a recovered store stops reporting its old error.
func TestStoreErrorClearedOnRecovery(t *testing.T) {
	d := mock.NewDomain("mock")
	file := filepath.Join(t.TempDir(), "store.yaml")
	e, err := engine.Build().Domains(d).Config(config.Configs{
		{Tuning: &config.Tuning{StoreRetryInterval: config.Duration(time.Millisecond)}}, // Before stores: applies to build-time Ensure.
		{Stores: []config.Store{{
			config.StoreKeyDomain: "mock",
			config.StoreKeyMock:   file,
		}}},
	}).Engine()
	require.NoError(t, err)

	q := mock.NewQuery(d.Class("foo"), "hello")
	r := &mock.Result{}

	// First query fails: the mock data file does not exist yet.
	require.Error(t, e.Get(context.Background(), q, nil, r))
	cs := e.StoreConfigsFor(d)
	require.Len(t, cs, 1)
	assert.Contains(t, cs[0], config.StoreKeyError, "failed store should report an error")
	count := cs[0][config.StoreKeyErrorCount]

	// Create the mock data file and retry after the retry interval.
	require.NoError(t, os.WriteFile(file, []byte("{}\n"), 0o666)) // Empty query map
	time.Sleep(2 * time.Millisecond)
	r = &mock.Result{}
	require.NoError(t, e.Get(context.Background(), q, nil, r))

	// Error must be cleared, but the error count is cumulative.
	cs = e.StoreConfigsFor(d)
	require.Len(t, cs, 1)
	assert.NotContains(t, cs[0], config.StoreKeyError, "recovered store must not report a stale error")
	assert.Equal(t, count, cs[0][config.StoreKeyErrorCount], "error count is cumulative")
}
