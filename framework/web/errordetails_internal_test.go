package web

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"flamingo.me/flamingo/v3/framework/flamingo"
)

type secretTemplateEngine struct{}

func (secretTemplateEngine) Render(context.Context, string, interface{}) (io.Reader, error) {
	return nil, errors.New("secret of the template engine")
}

type logSpy struct {
	flamingo.NullLogger
	lines *strings.Builder
}

func (l logSpy) WithContext(context.Context) flamingo.Logger            { return l }
func (l logSpy) WithField(flamingo.LogKey, interface{}) flamingo.Logger { return l }
func (l logSpy) Warn(args ...interface{})                               { fmt.Fprintln(l.lines, args...) }
func (l logSpy) Error(args ...interface{})                              { fmt.Fprintln(l.lines, args...) }

type errorDetailRoutes struct {
	responder    *Responder
	errorHandler Action
}

func (r errorDetailRoutes) Routes(registry *RouterRegistry) {
	for name, action := range map[string]Action{
		"servererror": func(ctx context.Context, _ *Request) Result {
			return r.responder.ServerErrorWithContext(ctx, errors.New("secret of the server error"))
		},
		// does not log by itself
		"direct": func(context.Context, *Request) Result {
			return r.responder.ServerErrorWithCodeAndTemplate(errors.New("secret of the direct error"), "error", 500)
		},
		"panic":      func(context.Context, *Request) Result { panic("secret of the panic") },
		"brokenpage": func(context.Context, *Request) Result { return r.responder.Render("page", nil) },
	} {
		registry.MustRoute("/"+name, name)
		registry.HandleAny(name, action)
	}

	registry.HandleAny(FlamingoError, r.errorHandler)
}

func TestErrorDetailsStayOutOfResponses(t *testing.T) {
	t.Parallel()

	for _, debug := range []bool{false, true} {
		logs := new(strings.Builder)
		logger := logSpy{lines: logs}
		responder := &Responder{engine: secretTemplateEngine{}, logger: logger, debug: debug}

		for handlerName, errorHandler := range map[string]Action{
			// what the framework's error controller does
			"error template fails": func(ctx context.Context, _ *Request) Result {
				err, _ := ctx.Value(RouterError).(error)

				return responder.ServerErrorWithContext(ctx, err)
			},
			// an application's own error handler, whose result fails
			"error handler fails": func(context.Context, *Request) Result { return responder.Render("error", nil) },
		} {
			router := &Router{
				eventRouter:       new(flamingo.DefaultEventRouter),
				logger:            logger,
				filterProvider:    func() []Filter { return nil },
				routesProvider:    func() []RoutesModule { return []RoutesModule{errorDetailRoutes{responder, errorHandler}} },
				responderProvider: func() *Responder { return responder },
			}
			handler := router.Handler()

			for _, path := range []string{"/servererror", "/direct", "/panic", "/brokenpage"} {
				// a server error result of the route itself does not call the error handler
				if handlerName == "error handler fails" && (path == "/servererror" || path == "/direct") {
					continue
				}

				logs.Reset()

				recorder := httptest.NewRecorder()

				handler.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil))

				name := handlerName + " " + path
				assert.Equal(t, http.StatusInternalServerError, recorder.Code, name)
				assert.Contains(t, logs.String(), "secret", "%s: the error must be logged", name)

				if handlerName == "error handler fails" {
					assert.Contains(t, logs.String(), "goroutine", "%s: the stack must be logged", name)
					assert.Equal(t, debug, strings.Contains(recorder.Body.String(), "goroutine"), "%s: stack in the body", name)
				} else {
					assert.Contains(t, logs.String(), "cannot write the error page", name)
				}

				if debug {
					assert.Contains(t, recorder.Body.String(), "secret", "%s, debug mode", name)
				} else {
					assert.NotContains(t, recorder.Body.String(), "secret", name)
					assert.Contains(t, recorder.Body.String(), "Internal Server Error", name)
				}
			}
		}
	}
}
