// Copyright: This file is part of korrel8r, released under https://github.com/korrel8r/korrel8r/blob/main/LICENSE

// Package session manages per-user sessions, each with its own Engine.
// Each session has a numeric ID for logging and a string Key for map lookup.
// Sessions expire after a configurable timeout of inactivity.
//
// Session key is the username resolved from a bearer token via TokenReview.
package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/korrel8r/korrel8r/internal/pkg/logging"
	"github.com/korrel8r/korrel8r/pkg/api/auth"
	"github.com/korrel8r/korrel8r/pkg/engine"
	"github.com/korrel8r/korrel8r/pkg/tokenreview"
)

var log = logging.Log()

// AuthError wraps authentication errors so middleware can distinguish them from other session errors.
type AuthError struct{ Err error }

func (e *AuthError) Error() string { return e.Err.Error() }
func (e *AuthError) Unwrap() error { return e.Err }

// Session holds per-user state including engine, console state, and configuration.
type Session struct {
	ID       string // Session ID: the username for per-user sessions, or "" for the shared session.
	Engine   *engine.Engine
	lastUsed atomic.Int64 // UnixNano timestamp for expiration, atomic for lock-free access.
	*consoleEvents
}

func (s *Session) String() string { return s.ID }

// FromContext returns the session from ctx. See [WithSession].
func FromContext(ctx context.Context) *Session {
	s, _ := ctx.Value(sessionKey{}).(*Session)
	return s
}

// WithSession returns a context with a session. See [FromContext].
func WithSession(ctx context.Context, s *Session) context.Context {
	return context.WithValue(ctx, sessionKey{}, s)
}

// Manager returns sessions by key.
type Manager interface {
	// Get the session for a context.
	Get(ctx context.Context) (*Session, error)
}

// singleManager always returns the same session, ignoring the context.
type singleManager struct {
	session *Session
}

func newSession(e *engine.Engine, id string) *Session {
	return &Session{
		ID:            id,
		Engine:        e,
		consoleEvents: newConsoleEvents(),
	}
}

// NewSingleManager returns a Manager that always returns the same session.
// There is no session isolation.
func NewSingleManager(e *engine.Engine) Manager {
	return &singleManager{session: newSession(e, "")}
}

func (m *singleManager) Get(ctx context.Context) (*Session, error) {
	return m.session, nil
}
func (m *singleManager) Close() {}

// entry holds a session that is initialized exactly once.
// Concurrent callers block on once.Do until the session is ready.
type entry struct {
	once    sync.Once
	session *Session
	err     error
}

// poolManager maps session keys to Sessions, with timeout-based cleanup.
type poolManager struct {
	sessions    sync.Map // map[string]*entry
	tokenReview *tokenreview.TokenReview
	factory     func() (*engine.Engine, error)
	timeout     time.Duration
	lastCleanup atomic.Int64
}

// NewTokenReviewManager creates a Manager that creates per-user sessions
// using bearer tokens and TokenReview to find the owning user-id.
func NewTokenReviewManager(tokenReview *tokenreview.TokenReview, timeout time.Duration, factory func() (*engine.Engine, error)) Manager {
	return Manager(&poolManager{timeout: timeout, tokenReview: tokenReview, factory: factory})
}

func (m *poolManager) id(ctx context.Context) (id string, err error) {
	defer func() {
		if err != nil {
			err = &AuthError{Err: fmt.Errorf("session authentication error: %w", err)}
		}
	}()
	token := auth.ContextToken(ctx)
	switch {
	case token == "":
		return "", errors.New("no bearer token in request")
	case m.tokenReview == nil:
		return "", errors.New("TokenReview is not available")
	default:
		return m.tokenReview.User(token)
	}
}

// Get returns the Session for the given context, creating a new session if needed.
func (m *poolManager) Get(ctx context.Context) (*Session, error) {
	id, err := m.id(ctx)
	if err != nil {
		return nil, err
	}

	v, _ := m.sessions.LoadOrStore(id, &entry{})
	e := v.(*entry)
	e.once.Do(func() {
		var eng *engine.Engine
		eng, e.err = m.factory()
		if e.err == nil {
			e.session = newSession(eng, id)
			log.V(1).Info("Session created", "session", id)
		}
	})
	if e.err != nil {
		log.Error(e.err, "Session create failed")
		m.sessions.CompareAndSwap(id, e, &entry{}) // Allow retry with a fresh entry.
		return nil, e.err
	}
	now := time.Now().UnixNano()
	e.session.lastUsed.Store(now)
	m.maybeCleanup(now)
	return e.session, nil
}

// maybeCleanup runs cleanup if timeout is enabled and enough time has passed since the last cleanup.
//
// Note this allows sessions to hang around longer if there is no activity, but in that case the
// server is not under pressure and the number of sessions is not growing.
func (m *poolManager) maybeCleanup(now int64) {
	if m.timeout <= 0 {
		return
	}
	last := m.lastCleanup.Load()
	if now-last < int64(m.timeout) {
		return
	}
	if !m.lastCleanup.CompareAndSwap(last, now) {
		return // Another goroutine is already cleaning up.
	}
	m.sessions.Range(func(key, value any) bool {
		ent := value.(*entry)
		if ent.session != nil && now-ent.session.lastUsed.Load() > int64(m.timeout) {
			log.V(2).Info("Session expired", "session", ent.session.ID)
			m.sessions.Delete(key)
		}
		return true
	})
}

type sessionKey struct{}

// UpdateRequest adds session and timeout to request context.
// Returns the request and cancel function for the timeout
func UpdateRequest(req *http.Request, sessions Manager) (*http.Request, func(), error) {
	ctx := req.Context()
	if s := FromContext(ctx); s != nil {
		// Session already resolved by an outer middleware (e.g. MCP over HTTP wrapping the
		// REST mux). Reuse it: skip re-authentication and re-applying the request timeout.
		return req, func() {}, nil
	}
	ctx = auth.WithToken(ctx, auth.HeaderToken(req.Header))
	ss, err := sessions.Get(ctx)
	if err != nil {
		return nil, func() {}, err
	}
	ctx = WithSession(ctx, ss)
	ctx, cancel := ss.Engine.WithTimeout(ctx, 0)
	req = req.WithContext(ctx)
	return req, cancel, nil
}

// Middleware enables authentication, session and timeout for an HTTP handler.
func Middleware(sessions Manager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			req, cancel, err := UpdateRequest(auth.UpdateRequest(r), sessions)
			if err != nil {
				status := http.StatusInternalServerError
				if _, ok := errors.AsType[*AuthError](err); ok {
					status = http.StatusUnauthorized
				}
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(status)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			defer cancel()
			next.ServeHTTP(w, req)
		})
	}
}
