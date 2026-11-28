package web

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"syscall"
	"testing"

	"github.com/gorilla/sessions"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"flamingo.me/flamingo/v3/framework/flamingo"
)

// brokenStore holds one session and fails the next loads, the way the Redis store does:
// with the session ID, no values and an error.
type brokenStore struct {
	values   map[interface{}]interface{}
	failures int
	// err is the error of a failing load
	err error
}

func (s *brokenStore) Get(r *http.Request, name string) (*sessions.Session, error) {
	return s.New(r, name)
}

func (s *brokenStore) New(r *http.Request, name string) (*sessions.Session, error) {
	session := sessions.NewSession(s, name)

	for _, cookie := range r.CookiesNamed(name) {
		session.ID = cookie.Value

		if s.failures > 0 {
			s.failures--

			return session, s.err
		}

		session.Values = maps.Clone(s.values)
	}

	return session, nil
}

func (s *brokenStore) Save(_ *http.Request, _ http.ResponseWriter, session *sessions.Session) error {
	s.values = maps.Clone(session.Values)

	return nil
}

type sessionRoutes struct{ action func(*Session) }

func (r sessionRoutes) Routes(registry *RouterRegistry) {
	registry.MustRoute("/", "home")
	registry.HandleAny("home", func(_ context.Context, req *Request) Result {
		r.action(req.Session())

		return &Response{}
	})
}

func TestSessionThatFailsToLoadIsKept(t *testing.T) {
	t.Parallel()

	const (
		blip       = 1
		persisting = 100
	)

	stored := map[interface{}]interface{}{"user": "alice"}
	reads := func(session *Session) {
		session.Load("user")
		session.Try("user")
		session.Flashes()
	}
	writes := func(session *Session) { session.Store("page", "cart") }
	clears := func(session *Session) { session.ClearAll() }

	for name, test := range map[string]struct {
		mode     sessionPersistLevel
		failures int
		action   func(*Session)
		want     map[interface{}]interface{}
	}{
		"Always, only reads":                {sessionSaveAlways, persisting, reads, stored},
		"Always, reads, loads again later":  {sessionSaveAlways, blip, reads, stored},
		"Always, writes, loads again later": {sessionSaveAlways, blip, writes, map[interface{}]interface{}{"user": "alice", "page": "cart"}},
		"Always, writes, still unreadable":  {sessionSaveAlways, persisting, writes, map[interface{}]interface{}{"page": "cart"}},
		"Always, clears":                    {sessionSaveAlways, blip, clears, map[interface{}]interface{}{}},
		"OnRead, only reads":                {sessionSaveOnRead, blip, reads, stored},
		"OnWrite, only reads":               {sessionSaveOnWrite, blip, reads, stored},
		"OnWrite, writes, still unreadable": {sessionSaveOnWrite, persisting, writes, stored},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			store := &brokenStore{values: maps.Clone(stored), failures: test.failures, err: errors.New("pool timeout")}
			assertStored(t, store, test.mode, test.action, test.want)
		})
	}

	t.Run("Always, Redis socket missing", func(t *testing.T) {
		t.Parallel()

		// go-redis reports a missing unix socket with an error that matches fs.ErrNotExist
		store := &brokenStore{values: maps.Clone(stored), failures: blip, err: os.NewSyscallError("connect", syscall.ENOENT)}
		assertStored(t, store, sessionSaveAlways, reads, stored)
	})
}

// assertStored serves one request with the action and compares what the store holds afterwards.
func assertStored(t *testing.T, store *brokenStore, mode sessionPersistLevel, action func(*Session), want map[interface{}]interface{}) {
	t.Helper()

	router := &Router{
		eventRouter:    new(flamingo.DefaultEventRouter),
		logger:         flamingo.NullLogger{},
		filterProvider: func() []Filter { return nil },
		routesProvider: func() []RoutesModule { return []RoutesModule{sessionRoutes{action}} },
		sessionStore:   &SessionStore{sessionStore: store, sessionName: "s", logger: flamingo.NullLogger{}, sessionSaveMode: mode},
	}

	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	request.Header.Set("Cookie", "s=id")
	router.Handler().ServeHTTP(httptest.NewRecorder(), request)

	assert.Equal(t, want, store.values)
}

func TestMissingSessionFileIsReplaced(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	dir := t.TempDir()
	store := &SessionStore{sessionStore: sessions.NewFilesystemStore(dir, []byte("secret")), sessionName: "s", logger: flamingo.NullLogger{}}

	first, err := store.LoadByRequest(ctx, &http.Request{Header: http.Header{}})
	require.NoError(t, err)

	header, err := store.Save(ctx, first)
	require.NoError(t, err)

	require.NoError(t, os.RemoveAll(dir))
	require.NoError(t, os.Mkdir(dir, 0o700))

	again, err := store.LoadByRequest(ctx, &http.Request{Header: http.Header{"Cookie": header["Set-Cookie"]}})
	require.Error(t, err)

	header, err = store.Save(ctx, again)
	require.NoError(t, err)
	assert.NotEmpty(t, header.Get("Set-Cookie"), "a session without a file has nothing to keep and is saved")
}
