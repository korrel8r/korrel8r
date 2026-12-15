// Copyright: This file is part of korrel8r, released under https://github.com/korrel8r/korrel8r/blob/main/LICENSE

package traverse

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/korrel8r/korrel8r/internal/pkg/test/mock"
	"github.com/korrel8r/korrel8r/pkg/config"
	"github.com/korrel8r/korrel8r/pkg/engine"
	"github.com/korrel8r/korrel8r/pkg/graph"
	"github.com/korrel8r/korrel8r/pkg/korrel8r"
	"github.com/korrel8r/korrel8r/pkg/result"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStartQueryError(t *testing.T) {
	b := mock.NewBuilder("d")
	e, err := engine.Build().Rules(b.Rule("ab", "d:a", "d:b", nil)).Stores(b.Store("d", nil)).Engine()
	require.NoError(t, err)
	failure := errors.New("backend rejected query")
	start := Start{Class: b.Class("d:a"), Queries: []korrel8r.Query{mock.NewQueryError(b.Class("d:a"), "bad", failure)}}
	for _, search := range []struct {
		name string
		run  func() (*graph.Graph, error)
	}{
		{"neighbors", func() (*graph.Graph, error) { return Neighbors(context.Background(), e, start, 1) }},
		{"goals", func() (*graph.Graph, error) {
			return Goals(context.Background(), e, start, []korrel8r.Class{b.Class("d:b")})
		}},
	} {
		t.Run(search.name, func(t *testing.T) {
			_, err := search.run()
			require.ErrorContains(t, err, failure.Error())
			assert.ErrorContains(t, err, "start query")
		})
	}
}

func TestEffectiveLimit(t *testing.T) {
	assert.Equal(t, 0, effectiveLimit(0, 0))
	assert.Equal(t, 5, effectiveLimit(5, 0))
	assert.Equal(t, 3, effectiveLimit(0, 3))
	assert.Equal(t, 3, effectiveLimit(5, 3))
	assert.Equal(t, 5, effectiveLimit(5, 8))
}

func TestTraverserTotalQueryLimit(t *testing.T) {
	b := mock.NewBuilder("d")
	e, err := engine.Build().Rules(b.Rule("ab", "d:a", "d:b", nil)).Engine()
	require.NoError(t, err)
	limit := 1
	tr := newTraverser(e, e.GraphData(), allLineIDs(e.GraphData()),
		&korrel8r.Constraint{TotalQueryLimit: &limit}, 1)
	ctx := context.Background()
	q1 := queryLine{Query: b.Query("d:b", "one")}
	q2 := queryLine{Query: b.Query("d:b", "two")}
	assert.False(t, tr.isDuplicate(ctx, q1))
	assert.True(t, tr.isDuplicate(ctx, q1), "duplicate must not consume budget")
	assert.True(t, tr.isDuplicate(ctx, q2))
	limitErr, ok := errors.AsType[*LimitError](tr.limitErr)
	require.True(t, ok)
	assert.Equal(t, "totalQueryLimit", limitErr.Name)
}

func TestAddObjectTotalLimitDeduplicates(t *testing.T) {
	class := mock.NewBuilder("d").Class("d:a")
	n := &nodeState{Node: &graph.Node{Result: result.New(class)}}
	n.mu.Lock()
	defer n.mu.Unlock()
	tr := &traverser{totalLimit: 2}
	ctx := context.Background()
	assert.True(t, tr.addObject(ctx, n, 1))
	assert.True(t, tr.addObject(ctx, n, 1)) // Duplicate under budget.
	assert.Equal(t, 1, tr.totalObjects)
	assert.True(t, tr.addObject(ctx, n, 2))
	assert.True(t, tr.addObject(ctx, n, 1)) // Duplicates at the limit are allowed.
	assert.True(t, tr.addObject(ctx, n, 2))
	assert.Nil(t, tr.limitErr)
	assert.Equal(t, 2, tr.totalObjects)
	assert.Equal(t, []korrel8r.Object{1, 2}, n.Result.List())

	assert.False(t, tr.addObject(ctx, n, 3))
	assert.Equal(t, &LimitError{Name: "totalLimit", Limit: 2}, tr.limitErr)
	assert.Equal(t, 2, tr.totalObjects)
	assert.Equal(t, []korrel8r.Object{1, 2}, n.Result.List())
}

func TestTraverserTotalLimit(t *testing.T) {
	b := mock.NewBuilder("d")
	e, err := engine.Build().Rules(
		b.Rule("ab", "d:a", "d:b", b.Query("d:b", "ab", 1, 2, 3)),
	).Stores(b.Store("d", nil)).Engine()
	require.NoError(t, err)
	limit := 2
	g, err := Neighbors(context.Background(), e, Start{
		Class: b.Class("d:a"), Objects: []korrel8r.Object{0},
		Constraint: &korrel8r.Constraint{TotalLimit: &limit},
	}, 1)
	require.Error(t, err)
	limitErr, ok := errors.AsType[*LimitError](err)
	require.True(t, ok)
	assert.Equal(t, "totalLimit", limitErr.Name)
	require.NotNil(t, g)
	require.NotNil(t, g.Truncation)
	assert.Equal(t, "totalLimit", g.Truncation.Condition)
	assert.Equal(t, 2, g.Truncation.Limit)
	assert.ElementsMatch(t, []string{"d:a[0]", "d:b[1]"}, g.NodeStrings(true))
}

type immediateGuard struct{}

func (immediateGuard) Register(cancel func()) func() {
	cancel()
	return func() {}
}

func TestMemoryPressureLimit(t *testing.T) {
	b := mock.NewBuilder("d")
	e, err := engine.Build().
		Tuning(&config.Tuning{MemoryPressureLimit: 90}).
		SearchGuard(immediateGuard{}).
		Rules(b.Rule("ab", "d:a", "d:b", nil)).
		Engine()
	require.NoError(t, err)

	g, err := Neighbors(context.Background(), e, Start{
		Class: b.Class("d:a"), Objects: []korrel8r.Object{0},
	}, 1)
	limitErr, ok := errors.AsType[*LimitError](err)
	require.True(t, ok)
	assert.Equal(t, "memoryPressure", limitErr.Name)
	assert.Equal(t, 90, limitErr.Limit)
	require.NotNil(t, g.Truncation)
	assert.Equal(t, "memoryPressure", g.Truncation.Condition)
}

type contextStore struct {
	domain   korrel8r.Domain
	started  chan struct{}
	canceled atomic.Bool
}

func (s *contextStore) Domain() korrel8r.Domain { return s.domain }

func (s *contextStore) Get(ctx context.Context, _ korrel8r.Query, _ *korrel8r.Constraint, _ korrel8r.Appender) error {
	close(s.started)
	<-ctx.Done()
	s.canceled.Store(true)
	return context.Cause(ctx)
}

type queryStartedGuard struct{ started <-chan struct{} }

func (g queryStartedGuard) Register(cancel func()) func() {
	go func() {
		<-g.started
		cancel()
	}()
	return func() {}
}

func TestMemoryPressureCancelsStoreQuery(t *testing.T) {
	b := mock.NewBuilder("d")
	store := &contextStore{domain: b.Domain("d"), started: make(chan struct{})}
	e, err := engine.Build().
		Tuning(&config.Tuning{MemoryPressureLimit: 80}).
		SearchGuard(queryStartedGuard{started: store.started}).
		Rules(b.Rule("ab", "d:a", "d:b", b.Query("d:b", "ab"))).
		Stores(store).
		Engine()
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err = Neighbors(ctx, e, Start{Class: b.Class("d:a"), Objects: []korrel8r.Object{0}}, 1)
	limitErr, ok := errors.AsType[*LimitError](err)
	require.True(t, ok, "expected memory-pressure LimitError, got %v", err)
	assert.Equal(t, "memoryPressure", limitErr.Name)
	assert.True(t, store.canceled.Load(), "store query did not observe cancellation")
}

func TestTraverserGoals(t *testing.T) {
	b := mock.NewBuilder("d")
	e, err := engine.Build().Rules(
		// Return 2 results, must follow both
		b.Rule("ab", "d:a", "d:b", b.Query("d:b", "", 1, 2)),
		// 2 rules, must follow both. Incorporate data from start object.
		b.Rule("bc1", "d:b", "d:c", func(start korrel8r.Object) ([]korrel8r.Query, error) {
			return []korrel8r.Query{b.Query("d:c", fmt.Sprintf("bc1/%v", start), start)}, nil
		}),
		b.Rule("bc2", "d:b", "d:c", func(start korrel8r.Object) ([]korrel8r.Query, error) {
			result := start.(int) + 10
			return []korrel8r.Query{b.Query("d:c", fmt.Sprintf("bc2/%v", start), result)}, nil
		}),
		b.Rule("cz", "d:c", "d:z", func(start korrel8r.Object) ([]korrel8r.Query, error) {
			return []korrel8r.Query{b.Query("d:z", fmt.Sprintf("cz/%v", start), start)}, nil
		}),
	).Stores(b.Store("d", nil)).Engine()
	require.NoError(t, err)

	for _, x := range []struct {
		start        Start
		goals        []korrel8r.Class
		lines, nodes []string
	}{
		{
			start: Start{Class: b.Class("d:a"), Objects: []korrel8r.Object{0}},
			goals: []korrel8r.Class{b.Class("d:z")},
			lines: []string{
				"ab(d:a->d:b)",
				"bc1(d:b->d:c)",
				"bc2(d:b->d:c)",
				"cz(d:c->d:z)",
			},
			nodes: []string{
				"d:a[0]",
				"d:b[1,2]",
				"d:c[1,11,12,2]",
				"d:z[1,11,12,2]",
			}},
	} {
		t.Run(fmt.Sprintf("%v->%v", x.start.Class, x.goals), func(t *testing.T) {
			g, err := Goals(context.Background(), e, x.start, x.goals)
			if assert.NoError(t, err) {
				assert.ElementsMatch(t, x.lines, g.LineStrings())
				assert.ElementsMatch(t, x.nodes, g.NodeStrings(true))
			}
		})
	}
}

func TestTraverserMultipleGoals(t *testing.T) {
	b := mock.NewBuilder("d")
	r := b.Rule
	// Two independent paths to two distinct goals.
	e, err := engine.Build().Rules(
		r("ab", "d:a", "d:b", b.Query("d:b", "ab", 1)),
		r("bc", "d:b", "d:c", b.Query("d:c", "bc", 2)),
		r("ax", "d:a", "d:x", b.Query("d:x", "ax", 3)),
		r("xy", "d:x", "d:y", b.Query("d:y", "xy", 4)),
		r("bz", "d:b", "d:z", b.Query("d:z", "bz", 7)),
	).Stores(b.Store("d", nil)).Engine()
	require.NoError(t, err)

	// Fan-out from a shared intermediate class to both goals.
	for _, x := range []struct {
		name  string
		goals []korrel8r.Class
		lines []string
		nodes []string
	}{
		{
			name:  "independent paths",
			goals: []korrel8r.Class{b.Class("d:c"), b.Class("d:y")},
			lines: []string{
				"ab(d:a->d:b)", "bc(d:b->d:c)",
				"ax(d:a->d:x)", "xy(d:x->d:y)",
			},
			nodes: []string{"d:a[0]", "d:b[1]", "d:c[2]", "d:x[3]", "d:y[4]"},
		},
		{
			name:  "shared intermediate",
			goals: []korrel8r.Class{b.Class("d:c"), b.Class("d:z")},
			lines: []string{
				"ab(d:a->d:b)", "bc(d:b->d:c)", "bz(d:b->d:z)",
			},
			nodes: []string{"d:a[0]", "d:b[1]", "d:c[2]", "d:z[7]"},
		},
		{
			name:  "goal on path to another goal",
			goals: []korrel8r.Class{b.Class("d:b"), b.Class("d:c")},
			lines: []string{
				"ab(d:a->d:b)", "bc(d:b->d:c)",
			},
			nodes: []string{"d:a[0]", "d:b[1]", "d:c[2]"},
		},
	} {
		t.Run(x.name, func(t *testing.T) {
			g, err := Goals(context.Background(), e, Start{Class: b.Class("d:a"), Objects: []korrel8r.Object{0}}, x.goals)
			require.NoError(t, err)
			// Every goal class must be reached with results, not just the first.
			for _, goal := range x.goals {
				node := g.NodeFor(goal)
				if assert.NotNil(t, node, "missing goal node %v", goal) {
					assert.NotEmpty(t, node.Result.List(), "no results for goal %v", goal)
				}
			}
			assert.ElementsMatch(t, x.lines, g.LineStrings())
			assert.ElementsMatch(t, x.nodes, g.NodeStrings(true))
		})
	}
}

func TestGoalsMultipleGoalsResults(t *testing.T) {
	b := mock.NewBuilder("d")
	r := b.Rule
	// Two independent paths, one to each goal class.
	e, err := engine.Build().Rules(
		r("ab", "d:a", "d:b", b.Query("d:b", "ab", 1)),
		r("bc", "d:b", "d:c", b.Query("d:c", "bc", 2)),
		r("ax", "d:a", "d:x", b.Query("d:x", "ax", 3)),
		r("xy", "d:x", "d:y", b.Query("d:y", "xy", 4)),
	).Stores(b.Store("d", nil)).Engine()
	require.NoError(t, err)

	start := Start{Class: b.Class("d:a"), Objects: []korrel8r.Object{0}}
	goalC, goalY := b.Class("d:c"), b.Class("d:y")
	g, err := Goals(context.Background(), e, start, []korrel8r.Class{goalC, goalY})
	require.NoError(t, err)

	// Each goal must appear in the result graph with its own results.
	if node := g.NodeFor(goalC); assert.NotNil(t, node, "missing results for goal %v", goalC) {
		assert.Equal(t, []korrel8r.Object{2}, node.Result.List())
	}
	if node := g.NodeFor(goalY); assert.NotNil(t, node, "missing results for goal %v", goalY) {
		assert.Equal(t, []korrel8r.Object{4}, node.Result.List())
	}
}

func TestTraverserTwoPaths(t *testing.T) {
	b := mock.NewBuilder("d")
	r := b.Rule
	e, err := engine.Build().Rules(
		r("ab", "d:a", "d:b", b.Query("d:b", "ab", 1)),
		r("bc", "d:b", "d:c", b.Query("d:c", "bc", 2)),
		r("ac", "d:a", "d:c", b.Query("d:c", "ac", 3)),
		r("ax", "d:a", "d:x", b.Query("d:x", "ax", 4)),
	).Stores(b.Store("d", nil)).Engine()
	require.NoError(t, err)

	t.Run("Neighbours", func(t *testing.T) {
		start := Start{Class: b.Class("d:a"), Objects: []korrel8r.Object{0}}
		g, err := Neighbors(context.Background(), e, start, 2)
		require.NoError(t, err)
		wantLines := []string{
			"ab(d:a->d:b)",
			"bc(d:b->d:c)",
			"ac(d:a->d:c)",
			"ax(d:a->d:x)",
		}
		wantNodes := []string{
			"d:a[0]",
			"d:b[1]",
			"d:c[2,3]",
			"d:x[4]",
		}
		if assert.NoError(t, err) {
			assert.ElementsMatch(t, wantLines, g.LineStrings())
			assert.ElementsMatch(t, wantNodes, g.NodeStrings(true))
		}
	})

	t.Run("Goals", func(t *testing.T) {
		start := Start{Class: b.Class("d:a"), Objects: []korrel8r.Object{0}}
		g, err := Goals(context.Background(), e, start, []korrel8r.Class{b.Class(("d:c"))})
		require.NoError(t, err)
		wantLines := []string{
			"ab(d:a->d:b)",
			"bc(d:b->d:c)",
			"ac(d:a->d:c)",
		}
		wantNodes := []string{
			"d:a[0]",
			"d:b[1]",
			"d:c[2,3]",
		}
		if assert.NoError(t, err) {
			assert.ElementsMatch(t, wantLines, g.LineStrings())
			assert.ElementsMatch(t, wantNodes, g.NodeStrings(true))
		}
	})
}

func TestTraverserCycle(t *testing.T) {
	t.Run("two_node_cycle", func(t *testing.T) {
		b := mock.NewBuilder("d")
		r := b.Rule
		e, err := engine.Build().Rules(
			r("ab", "d:a", "d:b", b.Query("d:b", "ab", 1)),
			r("ba", "d:b", "d:a", b.Query("d:a", "ba", 2)),
		).Stores(b.Store("d", nil)).Engine()
		require.NoError(t, err)

		start := Start{Class: b.Class("d:a"), Objects: []korrel8r.Object{0}}
		g, err := Neighbors(context.Background(), e, start, 2)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"ab(d:a->d:b)"}, g.LineStrings())
		assert.ElementsMatch(t, []string{"d:a[0]", "d:b[1]"}, g.NodeStrings(true))
	})

	t.Run("three_node_cycle", func(t *testing.T) {
		b := mock.NewBuilder("d")
		r := b.Rule
		e, err := engine.Build().Rules(
			r("ab", "d:a", "d:b", b.Query("d:b", "ab", 1)),
			r("bc", "d:b", "d:c", b.Query("d:c", "bc", 2)),
			r("ca", "d:c", "d:a", b.Query("d:a", "ca", 3)),
		).Stores(b.Store("d", nil)).Engine()
		require.NoError(t, err)

		start := Start{Class: b.Class("d:a"), Objects: []korrel8r.Object{0}}
		g, err := Neighbors(context.Background(), e, start, 3)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"ab(d:a->d:b)", "bc(d:b->d:c)"}, g.LineStrings())
		assert.ElementsMatch(t, []string{"d:a[0]", "d:b[1]", "d:c[2]"}, g.NodeStrings(true))
	})

	t.Run("cycle_with_branch", func(t *testing.T) {
		b := mock.NewBuilder("d")
		r := b.Rule
		e, err := engine.Build().Rules(
			r("ab", "d:a", "d:b", b.Query("d:b", "ab", 1)),
			r("bc", "d:b", "d:c", b.Query("d:c", "bc", 2)),
			r("ca", "d:c", "d:a", b.Query("d:a", "ca", 3)),
			r("ad", "d:a", "d:d", b.Query("d:d", "ad", 4)),
		).Stores(b.Store("d", nil)).Engine()
		require.NoError(t, err)

		start := Start{Class: b.Class("d:a"), Objects: []korrel8r.Object{0}}
		g, err := Neighbors(context.Background(), e, start, 3)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{
			"ab(d:a->d:b)",
			"bc(d:b->d:c)",
			"ad(d:a->d:d)",
		}, g.LineStrings())
		assert.ElementsMatch(t, []string{
			"d:a[0]", "d:b[1]", "d:c[2]", "d:d[4]",
		}, g.NodeStrings(true))
	})
}

// TestTraverserCycleUniqueQueries tests that cyclic rules generating unique queries
// on every application (defeating query deduplication) do not cause infinite recursion.
func TestTraverserCycleUniqueQueries(t *testing.T) {
	b := mock.NewBuilder("d")
	var counter atomic.Int64

	// Each application generates a new unique query with a new unique object,
	// so queryBox deduplication cannot stop the cycle.
	uniqueRule := func(goalClass string) mock.ApplyFunc {
		return func(start korrel8r.Object) ([]korrel8r.Query, error) {
			n := counter.Add(1)
			return []korrel8r.Query{
				b.Query(goalClass, fmt.Sprintf("unique-%d", n), fmt.Sprintf("obj-%d", n)),
			}, nil
		}
	}

	e, err := engine.Build().Rules(
		b.Rule("ab", "d:a", "d:b", uniqueRule("d:b")),
		b.Rule("ba", "d:b", "d:a", uniqueRule("d:a")),
	).Stores(b.Store("d", nil)).Engine()
	require.NoError(t, err)

	t.Run("Neighbors", func(t *testing.T) {
		counter.Store(0)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		start := Start{Class: b.Class("d:a"), Objects: []korrel8r.Object{"start"}}
		g, err := Neighbors(ctx, e, start, 5)
		require.NoError(t, err, "should terminate without context cancellation")
		// ba rule is skipped because it returns to the start node.
		assert.Len(t, g.LineStrings(), 1, "only ab line, ba is skipped")
		assert.Len(t, g.NodeStrings(true), 2, "only start and one neighbor")
		t.Logf("nodes: %v", g.NodeStrings(true))
		t.Logf("lines: %v", g.LineStrings())
	})

	t.Run("Goals", func(t *testing.T) {
		counter.Store(0)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		start := Start{Class: b.Class("d:a"), Objects: []korrel8r.Object{"start"}}
		g, err := Goals(ctx, e, start, []korrel8r.Class{b.Class("d:b")})
		require.NoError(t, err, "should terminate without context cancellation")
		assert.NotEmpty(t, g.NodeStrings(true), "should have results")
		t.Logf("nodes: %v", g.NodeStrings(true))
		t.Logf("lines: %v", g.LineStrings())
	})
}

func TestTraverserNoStartCycle(t *testing.T) {
	t.Run("Neighbors_skips_back_to_start", func(t *testing.T) {
		b := mock.NewBuilder("d")
		r := b.Rule
		e, err := engine.Build().Rules(
			r("ab", "d:a", "d:b", b.Query("d:b", "ab", 1)),
			r("bc", "d:b", "d:c", b.Query("d:c", "bc", 2)),
			r("ca", "d:c", "d:a", b.Query("d:a", "ca", 3)),
			r("cd", "d:c", "d:d", b.Query("d:d", "cd", 4)),
		).Stores(b.Store("d", nil)).Engine()
		require.NoError(t, err)

		start := Start{Class: b.Class("d:a"), Objects: []korrel8r.Object{0}}
		g, err := Neighbors(context.Background(), e, start, 4)
		require.NoError(t, err)
		// ca rule is skipped: it returns to the start class.
		// cd rule fires: it goes to a new class.
		assert.ElementsMatch(t, []string{
			"ab(d:a->d:b)",
			"bc(d:b->d:c)",
			"cd(d:c->d:d)",
		}, g.LineStrings())
		assert.ElementsMatch(t, []string{
			"d:a[0]", "d:b[1]", "d:c[2]", "d:d[4]",
		}, g.NodeStrings(true))
	})

	t.Run("Goals_skips_back_to_start", func(t *testing.T) {
		b := mock.NewBuilder("d")
		r := b.Rule
		e, err := engine.Build().Rules(
			r("ab", "d:a", "d:b", b.Query("d:b", "ab", 1)),
			r("ba", "d:b", "d:a", b.Query("d:a", "ba", 2)),
			r("bc", "d:b", "d:c", b.Query("d:c", "bc", 3)),
		).Stores(b.Store("d", nil)).Engine()
		require.NoError(t, err)

		start := Start{Class: b.Class("d:a"), Objects: []korrel8r.Object{0}}
		g, err := Goals(context.Background(), e, start, []korrel8r.Class{b.Class("d:c")})
		require.NoError(t, err)
		// ba rule is skipped: it returns to the start class.
		assert.ElementsMatch(t, []string{
			"ab(d:a->d:b)",
			"bc(d:b->d:c)",
		}, g.LineStrings())
		assert.ElementsMatch(t, []string{
			"d:a[0]", "d:b[1]", "d:c[3]",
		}, g.NodeStrings(true))
	})
}

func TestTraverserNeighbors(t *testing.T) {
	b := mock.NewBuilder("d")
	r := b.Rule
	e, err := engine.Build().Rules(
		r("ab", "d:a", "d:b", b.Query("d:b", "ab", 1)),
		r("ac", "d:a", "d:c", b.Query("d:c", "ac", 2)),
		r("bx", "d:b", "d:x", b.Query("d:x", "bx", 3)),
		r("cy", "d:c", "d:y", b.Query("d:y", "cy", 4)),
		r("yz", "d:y", "d:z", b.Query("d:z", "yz", 5)),
		r("zq", "d:z", "d:q", b.Query("d:q", "zq", 6)),
	).Stores(b.Store("d", nil)).Engine()
	require.NoError(t, err)

	for _, x := range []struct {
		depth int
		lines []string
		nodes []string
	}{
		{
			depth: 0,
			lines: []string{},
			nodes: []string{"d:a[0]"},
		},
		{
			depth: 1, lines: []string{
				"ab(d:a->d:b)",
				"ac(d:a->d:c)",
			},
			nodes: []string{
				"d:a[0]",
				"d:b[1]",
				"d:c[2]",
			},
		},
		{
			depth: 2,
			lines: []string{
				"ab(d:a->d:b)",
				"ac(d:a->d:c)",
				"bx(d:b->d:x)",
				"cy(d:c->d:y)",
			},
			nodes: []string{
				"d:a[0]",
				"d:b[1]",
				"d:c[2]",
				"d:x[3]",
				"d:y[4]",
			},
		},
		{
			depth: 3,
			lines: []string{
				"ab(d:a->d:b)",
				"ac(d:a->d:c)",
				"bx(d:b->d:x)",
				"cy(d:c->d:y)",
				"yz(d:y->d:z)",
			},
			nodes: []string{
				"d:a[0]",
				"d:b[1]",
				"d:c[2]",
				"d:x[3]",
				"d:y[4]",
				"d:z[5]",
			},
		},
		{
			depth: 4,
			lines: []string{
				"ab(d:a->d:b)",
				"ac(d:a->d:c)",
				"bx(d:b->d:x)",
				"cy(d:c->d:y)",
				"yz(d:y->d:z)",
				"zq(d:z->d:q)",
			},
			nodes: []string{
				"d:a[0]",
				"d:b[1]",
				"d:c[2]",
				"d:x[3]",
				"d:y[4]",
				"d:z[5]",
				"d:q[6]",
			},
		},
	} {
		t.Run(fmt.Sprintf("depth %v", x.depth), func(t *testing.T) {
			start := Start{Class: b.Class("d:a"), Objects: []korrel8r.Object{0}}
			g, err := Neighbors(context.Background(), e, start, x.depth)
			if assert.NoError(t, err) {
				assert.ElementsMatch(t, x.lines, g.LineStrings())
				assert.ElementsMatch(t, x.nodes, g.NodeStrings(true))
			}
		})
	}
}

func TestNewTraverser_LazyNodeState(t *testing.T) {
	b := mock.NewBuilder("d")
	e, err := engine.Build().Rules(
		b.Rule("ab", "d:a", "d:b", nil),
		b.Rule("bc", "d:b", "d:c", nil),
	).Engine()
	require.NoError(t, err)

	tr := newTraverser(e, e.GraphData(), allLineIDs(e.GraphData()), nil, 2)
	for id, state := range tr.nodeState {
		assert.Nil(t, state, "node %d state must be lazy", id)
	}
	for id, routing := range tr.nodeRouting {
		assert.NotNil(t, routing.class, "node %d routing metadata", id)
	}

	a, ok := e.GraphData().NodeID(b.Class("d:a"))
	require.True(t, ok)
	state := tr.getOrCreateNodeState(a)
	require.NotNil(t, state)
	assert.Same(t, state, tr.getOrCreateNodeState(a))
	assert.NotNil(t, tr.nodeState[a])
}

func TestTraverser_SearchOwnedLines(t *testing.T) {
	b := mock.NewBuilder("d")
	e, err := engine.Build().Rules(b.Rule("ab", "d:a", "d:b", nil)).Engine()
	require.NoError(t, err)
	data := e.GraphData()
	first := newTraverser(e, data, []int{0}, nil, 1)
	second := newTraverser(e, data, []int{0}, nil, 1)
	require.Nil(t, first.lines)
	require.Nil(t, second.lines)
	line := first.initLine(0)
	query := b.Query("d:b", "ab")
	line.Queries.Set(query, 1)
	assert.Same(t, line, first.initLine(0))
	assert.Equal(t, 1, first.initLine(0).Queries.Get(query))
	other := second.initLine(0)
	assert.NotSame(t, line, other)
	assert.NotSame(t, line.Start(), other.Start())
	assert.NotSame(t, line.Goal(), other.Goal())
	assert.Empty(t, other.Queries)
	assert.Empty(t, data.NewLine(0, line.Start(), line.Goal()).Queries)

	first.getOrCreateNodeState(line.From().ID()).Result.Append(1)
	first.getOrCreateNodeState(line.To().ID()).Result.Append(2)
	assert.True(t, other.Start().Empty())
	assert.True(t, other.Goal().Empty())
	g := first.buildGraph()
	stored := g.FindLine(b.Class("d:a"), b.Class("d:b"), line.Rule)
	require.Same(t, line, stored)
	assert.Equal(t, 1, stored.Queries.Get(query))
	assert.Same(t, g.NodeFor(b.Class("d:a")), stored.Start())
	assert.Same(t, g.NodeFor(b.Class("d:b")), stored.Goal())
}

func TestTraverser_ScopedLineIdentity(t *testing.T) {
	b := mock.NewBuilder("d")
	rule := b.Rule("ab", "d:a", "d:b", nil)
	parallel := b.Rule("parallel", "d:a", "d:b", nil)
	e, err := engine.Build().Rules(rule, parallel).Engine()
	require.NoError(t, err)
	data := graph.NewData(rule, parallel, rule)
	a, _ := data.NodeID(b.Class("d:a"))
	z, _ := data.NodeID(b.Class("d:b"))
	for _, tc := range []struct {
		scope []int
		want  int
	}{
		{nil, -1}, {[]int{0}, 0}, {[]int{0, 2}, 2},
		{[]int{2, 0}, 0}, {[]int{2, 0, 2}, 2},
	} {
		tr := newTraverser(e, data, tc.scope, nil, 1)
		assert.Equal(t, tc.want, tr.scopedLine(a, z, rule), "scope %v", tc.scope)
		assert.Equal(t, -1, tr.scopedLine(a, z, parallel))
		assert.Equal(t, -1, tr.scopedLine(z, a, rule))
		assert.Nil(t, tr.lines, "routing must not allocate mutable lines")
	}
	tr := newTraverser(e, data, []int{0, 1, 2}, nil, 1)
	assert.Equal(t, 2, tr.scopedLine(a, z, rule))
	assert.Equal(t, 1, tr.scopedLine(a, z, parallel))
	first, second := tr.initLine(2), tr.initLine(1)
	assert.NotSame(t, first, second)
	assert.Same(t, first, tr.initLine(tr.scopedLine(a, z, rule)))
	assert.Len(t, tr.lines, 2)
}

func TestNeighborScope(t *testing.T) {
	b := mock.NewBuilder("d")
	r := b.Rule
	d := graph.NewData(
		r("aa", "d:a", "d:a", nil),
		r("ab1", "d:a", "d:b", nil),
		r("ab2", "d:a", "d:b", nil),
		r("ac", "d:a", "d:c", nil),
		r("ba", "d:b", "d:a", nil), // Back edge to a shallower node.
		r("bc", "d:b", "d:c", nil), // Cross edge at the same depth.
		r("cd", "d:c", "d:d", nil),
		r("de", "d:d", "d:e", nil),
	)

	for _, tt := range []struct {
		depth int
		want  []string
	}{
		{depth: -1, want: []string{}},
		{depth: 0, want: []string{}},
		{depth: 1, want: []string{
			"aa(d:a->d:a)", "ab1(d:a->d:b)", "ab2(d:a->d:b)", "ac(d:a->d:c)",
		}},
		{depth: 2, want: []string{
			"aa(d:a->d:a)", "ab1(d:a->d:b)", "ab2(d:a->d:b)", "ac(d:a->d:c)",
			"bc(d:b->d:c)", "cd(d:c->d:d)",
		}},
	} {
		t.Run(fmt.Sprintf("depth_%d", tt.depth), func(t *testing.T) {
			lines, err := neighborScope(d, b.Class("d:a"), tt.depth)
			require.NoError(t, err)
			assert.Equal(t, tt.want, lineStrings(d, lines))
		})
	}
}

func TestNeighborScope_BadStart(t *testing.T) {
	b := mock.NewBuilder("d")
	d := graph.NewData(b.Rule("ab", "d:a", "d:b", nil))
	_, err := neighborScope(d, b.Class("d:missing"), 1)
	assert.Error(t, err)
}

func allLineIDs(data *graph.Data) []int {
	ids := make([]int, data.LineCount())
	for i := range ids {
		ids[i] = i
	}
	return ids
}

func lineStrings(data *graph.Data, lines []int) []string {
	s := make([]string, len(lines))
	for i, id := range lines {
		from, to := data.Endpoints(id)
		s[i] = data.NewLine(id, data.NewNode(from), data.NewNode(to)).String()
	}
	return s
}

func TestGoalScope(t *testing.T) {
	b := mock.NewBuilder("d")
	r := b.Rule
	// Paths:
	// a-(b1,b2)-c len(3)
	// a-(b1,b2)-c-d len(4)
	// a-x-y-z-d len(5)
	g := graph.NewData(
		r("ab", "d:a", "d:b", nil),
		r("bc1", "d:b", "d:c", nil),
		r("bc2", "d:b", "d:c", nil),
		r("cd", "d:c", "d:d", nil),
		r("ax", "d:a", "d:x", nil),
		r("xy", "d:x", "d:y", nil),
		r("yz", "d:y", "d:z", nil),
		r("za", "d:z", "d:a", nil), // Cycle
		r("zd", "d:z", "d:d", nil),
		r("ze", "d:z", "d:e", nil),
		r("ed", "d:e", "d:d", nil),
	).FullGraph()

	for _, x := range []struct {
		name  string
		start korrel8r.Class
		goals []korrel8r.Class
		lines []string
	}{
		{
			name:  "shortest",
			start: b.Class("d:a"),
			goals: b.Classes("d:c"),
			lines: []string{"ab(d:a->d:b)", "bc1(d:b->d:c)", "bc2(d:b->d:c)"},
		},
		{
			name:  "k-shortest+1",
			start: b.Class("d:a"),
			goals: b.Classes("d:d"),
			lines: []string{
				"ab(d:a->d:b)", "bc1(d:b->d:c)", "bc2(d:b->d:c)", "cd(d:c->d:d)",
				"ax(d:a->d:x)", "xy(d:x->d:y)", "yz(d:y->d:z)", "zd(d:z->d:d)"},
		},
		{
			name:  "cycle",
			start: b.Class("d:a"),
			goals: b.Classes("d:z"),
			lines: []string{"ax(d:a->d:x)", "xy(d:x->d:y)", "yz(d:y->d:z)"},
		},
	} {
		t.Run(x.name, func(t *testing.T) {
			lines, err := goalScope(g.Data, x.start, x.goals)
			if assert.NoError(t, err) {
				assert.ElementsMatch(t, x.lines, lineStrings(g.Data, lines))
			}
		})
	}

	t.Run("error_bad_start", func(t *testing.T) {
		_, err := goalScope(g.Data, b.Class("d:missing"), b.Classes("d:b"))
		assert.Error(t, err)
	})

	t.Run("error_bad_goal", func(t *testing.T) {
		_, err := goalScope(g.Data, b.Class("d:a"), b.Classes("d:missing"))
		assert.Error(t, err)
	})
}

// TestQueryLimitStrict verifies that constraint.queryLimit is a strict cap on queries
// executed per goal class, even when concurrent workers race to start queries for it.
func TestQueryLimitStrict(t *testing.T) {
	for _, limit := range []int{1, 3, 10} {
		t.Run(fmt.Sprintf("limit=%d", limit), func(t *testing.T) {
			b := mock.NewBuilder("d")
			var calls atomic.Int64
			store := b.Store("d", nil).(*mock.Store)
			store.Delay = time.Millisecond // Let workers overlap.
			store.AddLookup(func(q korrel8r.Query) ([]korrel8r.Object, error) {
				if q.Class() == b.Class("d:b") {
					calls.Add(1)
				}
				return nil, nil
			})
			// Each start object generates a distinct query for class d:b.
			rule := b.Rule("ab", "d:a", "d:b", mock.ApplyFunc(func(o korrel8r.Object) ([]korrel8r.Query, error) {
				return []korrel8r.Query{b.Query("d:b", fmt.Sprint("q", o), o)}, nil
			}))
			e, err := engine.Build().Rules(rule).Stores(store).Engine()
			require.NoError(t, err)

			var objects []korrel8r.Object
			for i := range 50 {
				objects = append(objects, i)
			}
			g, err := Neighbors(context.Background(), e, Start{
				Class: b.Class("d:a"), Objects: objects,
				Constraint: &korrel8r.Constraint{QueryLimit: &limit},
			}, 1)
			require.NoError(t, err)
			require.NotNil(t, g)
			assert.EqualValues(t, limit, calls.Load(), "exactly queryLimit queries must run for the class")
		})
	}
}

// TestQueryLimitDefaultUnlimited verifies the default constraint has no per-class
// query cap: every generated query runs even when there are more than the old
// default of 10 for a single class.
// countingEngine builds a single-rule a->b engine whose store counts queries
// for class d:b and returns one object per query.
func countingEngine(t *testing.T, b *mock.Builder) (*engine.Engine, func() int64) {
	t.Helper()
	var calls atomic.Int64
	store := b.Store("d", nil).(*mock.Store)
	store.AddLookup(func(q korrel8r.Query) ([]korrel8r.Object, error) {
		if q.Class() == b.Class("d:b") {
			calls.Add(1)
			return []korrel8r.Object{q.Data()}, nil
		}
		return nil, nil
	})
	rule := b.Rule("ab", "d:a", "d:b", mock.ApplyFunc(func(o korrel8r.Object) ([]korrel8r.Query, error) {
		return []korrel8r.Query{b.Query("d:b", fmt.Sprint("q", o), o)}, nil
	}))
	e, err := engine.Build().Rules(rule).Stores(store).Engine()
	require.NoError(t, err)
	return e, calls.Load
}

func intRange(n int) (objects []korrel8r.Object) {
	for i := range n {
		objects = append(objects, i)
	}
	return objects
}

// TestQueryLimitDefaultUnlimited: the default constraint has no per-class query
// cap, so every generated query runs.
func TestQueryLimitDefaultUnlimited(t *testing.T) {
	b := mock.NewBuilder("d")
	e, calls := countingEngine(t, b)
	g, err := Neighbors(context.Background(), e, Start{
		Class: b.Class("d:a"), Objects: intRange(50),
		Constraint: &korrel8r.Constraint{}, // Defaults only, no explicit queryLimit.
	}, 1)
	require.NoError(t, err)
	assert.EqualValues(t, 50, calls(), "with no queryLimit, all queries must run")
	assert.Nil(t, g.Truncation, "no truncation when nothing is capped")
}

// TestQueryLimitTruncation: a set queryLimit skips queries, results found before
// the cap survive, and the graph is marked truncated instead of silently losing them.
func TestQueryLimitTruncation(t *testing.T) {
	b := mock.NewBuilder("d")
	limit := 3
	e, _ := countingEngine(t, b)
	g, err := Neighbors(context.Background(), e, Start{
		Class: b.Class("d:a"), Objects: intRange(10),
		Constraint: &korrel8r.Constraint{QueryLimit: &limit},
	}, 1)
	require.NoError(t, err)
	assert.Equal(t, graph.Truncation{Condition: "queryLimit", Limit: limit}, *g.Truncation)
	if node := g.NodeFor(b.Class("d:b")); assert.NotNil(t, node) {
		assert.NotEmpty(t, node.Result.List())
	}
}

// slowEngine builds a single-rule a->b engine whose store is slower than the
// deadlines used in the timeout tests.
func slowEngine(t *testing.T, b *mock.Builder) *engine.Engine {
	t.Helper()
	store := b.Store("d", nil).(*mock.Store)
	store.Delay = 200 * time.Millisecond
	e, err := engine.Build().Rules(b.Rule("ab", "d:a", "d:b", b.Query("d:b", "ab", 1))).Stores(store).Engine()
	require.NoError(t, err)
	return e
}

func search(ctx context.Context, e *engine.Engine, start korrel8r.Class) (*graph.Graph, error) {
	return Neighbors(ctx, e, Start{Class: start, Objects: []korrel8r.Object{0}}, 2)
}

// TestTimeoutPartialResult: a search cut short by the deadline returns a
// successful partial graph with truncation condition "timeout", not an error.
func TestTimeoutPartialResult(t *testing.T) {
	b := mock.NewBuilder("d")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	g, err := search(ctx, slowEngine(t, b), b.Class("d:a"))
	require.NoError(t, err, "a timed-out search must not be an error")
	assert.NotNil(t, g.NodeFor(b.Class("d:a")), "start node must be in the partial graph")
	assert.Equal(t, &graph.Truncation{Condition: "timeout"}, g.Truncation)
}

// TestClientCancelStillError: client cancellation (not a deadline) is still an
// error, never a partial result.
func TestClientCancelStillError(t *testing.T) {
	b := mock.NewBuilder("d")
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(10 * time.Millisecond)
		cancel()
	}()
	g, err := search(ctx, slowEngine(t, b), b.Class("d:a"))
	assert.Error(t, err, "client cancellation must remain an error")
	assert.Nil(t, g.Truncation, "cancellation must not be reported as truncation")
}
