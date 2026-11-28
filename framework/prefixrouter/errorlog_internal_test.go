package prefixrouter

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"flamingo.me/flamingo/v3/framework/config"
	"flamingo.me/flamingo/v3/framework/flamingo"
)

type (
	errorLogSpy struct {
		flamingo.NullLogger
		errors chan string
	}

	startSpy chan string

	panickingHandler struct{}
)

func (l errorLogSpy) WithField(flamingo.LogKey, interface{}) flamingo.Logger { return l }

func (l errorLogSpy) Error(args ...interface{}) { l.errors <- fmt.Sprint(args...) }

func (s startSpy) Dispatch(_ context.Context, event flamingo.Event) {
	if started, ok := event.(*flamingo.ServerStartEvent); ok {
		s <- started.Port
	}
}

func (panickingHandler) TryServeHTTP(http.ResponseWriter, *http.Request) (bool, error) {
	panic("boom")
}

func TestServerErrorsReachTheLogger(t *testing.T) {
	t.Parallel()

	logger := errorLogSpy{errors: make(chan string, 1)}
	started := make(startSpy, 1)
	module := &Module{logger: logger, eventRouter: started}
	addr := "127.0.0.1:0"

	go module.serve(&config.Area{Name: "root"}, http.NewServeMux(), &addr, nil, []OptionalHandler{panickingHandler{}}, nil)(nil, nil)

	port := <-started

	t.Cleanup(func() { module.Notify(context.Background(), &flamingo.ShutdownEvent{}) })

	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:"+port+"/", nil)
	require.NoError(t, err)

	response, err := http.DefaultClient.Do(request)
	if err == nil {
		require.NoError(t, response.Body.Close())
	}

	select {
	case message := <-logger.errors:
		assert.Contains(t, message, "boom")
		assert.NotRegexp(t, `\n$`, message)
	case <-time.After(5 * time.Second):
		t.Fatal("the server error did not reach the logger")
	}
}
