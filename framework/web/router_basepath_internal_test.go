package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"

	"flamingo.me/flamingo/v3/framework/flamingo"
)

type basePathRoutes struct{}

func (basePathRoutes) Routes(registry *RouterRegistry) {
	serve := func(name string) Action {
		return func(context.Context, *Request) Result {
			return &Response{Header: http.Header{"X-Route": []string{name}}}
		}
	}

	registry.MustRoute("/", "home")
	registry.HandleAny("home", serve("home"))
	registry.MustRoute("/admin", "admin")
	registry.HandleAny("admin", serve("admin"))
	registry.HandleAny(FlamingoNotfound, serve("not found"))
}

func TestRouterRemovesBasePathAtPathSegment(t *testing.T) {
	t.Parallel()

	router := &Router{
		base:           &url.URL{Path: "/en"},
		eventRouter:    new(flamingo.DefaultEventRouter),
		logger:         flamingo.NullLogger{},
		filterProvider: func() []Filter { return nil },
		routesProvider: func() []RoutesModule { return []RoutesModule{basePathRoutes{}} },
	}
	handler := router.Handler()

	for path, want := range map[string]string{
		"/en":       "home",
		"/en/":      "home",
		"/en/admin": "admin",
		// a proxy or the prefix router may have removed the base path already
		"/admin":    "admin",
		"/enadmin":  "not found",
		"/en-admin": "not found",
	} {
		recorder := httptest.NewRecorder()

		handler.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil))

		assert.Equal(t, want, recorder.Header().Get("X-Route"), path)
	}
}
