package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"

	"flamingo.me/flamingo/v3/framework/flamingo"
)

type (
	recordingFilter struct {
		name  string
		calls *[]string
	}

	recordingPrioritizedFilter struct {
		recordingFilter
		priority int
	}

	homeRoutes struct{}
)

func (f recordingFilter) Filter(ctx context.Context, req *Request, w http.ResponseWriter, chain *FilterChain) Result {
	*f.calls = append(*f.calls, f.name)

	return chain.Next(ctx, req, w)
}

func (f recordingPrioritizedFilter) Priority() int { return f.priority }

func (homeRoutes) Routes(registry *RouterRegistry) {
	registry.MustRoute("/", "home")
	registry.HandleAny("home", func(context.Context, *Request) Result { return &Response{} })
}

func TestRouterRunsFiltersByPriority(t *testing.T) {
	t.Parallel()

	var calls []string

	plain := func(name string) Filter { return recordingFilter{name: name, calls: &calls} }
	prioritized := func(name string, priority int) Filter {
		return recordingPrioritizedFilter{recordingFilter: recordingFilter{name: name, calls: &calls}, priority: priority}
	}

	// Go sorts short lists stably by chance, so keeping the order needs many equal filters to show.
	const equal = 20

	filters := make([]Filter, 0, equal+6)
	filters = append(filters,
		plain("first plain"),
		prioritized("negative", -1),
		prioritized("ten", 10),
		prioritized("one", 1),
		plain("second plain"),
		prioritized("also ten", 10),
	)
	want := make([]string, 0, equal+6)
	want = append(want, "ten", "also ten", "one", "first plain", "second plain")

	for i := range equal {
		name := "plain " + strconv.Itoa(i)
		filters = append(filters, plain(name))
		want = append(want, name)
	}

	want = append(want, "negative")

	router := &Router{
		eventRouter:    new(flamingo.DefaultEventRouter),
		logger:         flamingo.NullLogger{},
		routesProvider: func() []RoutesModule { return []RoutesModule{homeRoutes{}} },
		filterProvider: func() []Filter { return filters },
	}
	handler := router.Handler()

	for range 2 {
		calls = nil

		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))
		assert.Equal(t, want, calls)
	}
}
