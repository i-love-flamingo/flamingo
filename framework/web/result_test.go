package web

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"flamingo.me/flamingo/v3/framework/flamingo"
)

type failingTemplateEngine struct{}

func (failingTemplateEngine) Render(context.Context, string, interface{}) (io.Reader, error) {
	return nil, errors.New("template not found")
}

func (failingTemplateEngine) RenderPartials(context.Context, string, interface{}, []string) (map[string]io.Reader, error) {
	return nil, errors.New("template not found")
}

type pageTemplateEngine struct{}

func (pageTemplateEngine) Render(_ context.Context, name string, _ interface{}) (io.Reader, error) {
	return strings.NewReader("page " + name), nil
}

func TestErrorPage(t *testing.T) {
	t.Parallel()

	responder := &Responder{engine: pageTemplateEngine{}, logger: flamingo.NullLogger{}, templateNotFound: "404"}
	recorder := httptest.NewRecorder()

	require.NoError(t, responder.NotFound(errors.New("cause")).Apply(context.Background(), recorder))
	assert.Equal(t, http.StatusNotFound, recorder.Code)
	assert.Equal(t, "page 404", recorder.Body.String())
	assert.Equal(t, "text/html; charset=utf-8", recorder.Header().Get("Content-Type"))
}

func TestFailingTemplate(t *testing.T) {
	t.Parallel()

	responder := &Responder{engine: failingTemplateEngine{}, logger: flamingo.NullLogger{}}
	cause := errors.New("cause")

	contexts := map[string]context.Context{
		"page": context.Background(),
		"partial": ContextWithRequest(context.Background(), CreateRequest(
			&http.Request{Header: http.Header{"X-Partial": []string{"content"}}}, nil,
		)),
	}

	for name, ctx := range contexts {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			for status, response := range map[int]*ServerErrorResponse{
				http.StatusBadRequest:          responder.BadRequestWithContext(ctx, cause),
				http.StatusForbidden:           responder.ForbiddenWithContext(ctx, cause),
				http.StatusNotFound:            responder.NotFoundWithContext(ctx, cause),
				http.StatusInternalServerError: responder.ServerErrorWithContext(ctx, cause),
				http.StatusServiceUnavailable:  responder.UnavailableWithContext(ctx, cause),
			} {
				recorder := httptest.NewRecorder()

				require.NoError(t, response.Apply(ctx, recorder))
				assert.Equal(t, status, recorder.Code)
				assert.Equal(t, "cause\n", recorder.Body.String(), "status %d", status)
			}

			recorder := httptest.NewRecorder()

			require.Error(t, responder.Render("page", nil).Apply(ctx, recorder))
			assert.Equal(t, http.StatusInternalServerError, recorder.Code, "a normal page")
			assert.Empty(t, recorder.Body.String(), "a normal page must not show the rendering error")
		})
	}
}

func TestEmptyResults(t *testing.T) {
	recorder := httptest.NewRecorder()
	assert.NoError(t, new(Response).Apply(context.Background(), recorder))
	assert.Equal(t, http.StatusOK, recorder.Code)

	recorder = httptest.NewRecorder()
	assert.Error(t, new(RouteRedirectResponse).Apply(context.Background(), recorder))

	recorder = httptest.NewRecorder()
	assert.Error(t, new(URLRedirectResponse).Apply(context.Background(), recorder))

	recorder = httptest.NewRecorder()
	assert.NoError(t, new(DataResponse).Apply(context.Background(), recorder))
	assert.Equal(t, http.StatusOK, recorder.Code)

	recorder = httptest.NewRecorder()
	assert.NoError(t, new(RenderResponse).Apply(context.Background(), recorder))
	assert.Equal(t, http.StatusOK, recorder.Code)

	recorder = httptest.NewRecorder()
	assert.NoError(t, new(ServerErrorResponse).Apply(context.Background(), recorder))
	assert.Equal(t, http.StatusInternalServerError, recorder.Code)
}

func TestErrorTemplates(t *testing.T) {
	t.Parallel()

	responder := &Responder{
		logger:                flamingo.NullLogger{},
		templateBadRequest:    "400",
		templateForbidden:     "403",
		templateNotFound:      "404",
		templateUnavailable:   "503",
		templateErrorWithCode: "withCode",
	}
	cause := errors.New("cause")

	assert.Equal(t, "400", responder.BadRequestWithContext(context.Background(), cause).Template)
	assert.Equal(t, "403", responder.Forbidden(cause).Template)
	assert.Equal(t, "404", responder.NotFound(cause).Template)
	assert.Equal(t, "503", responder.Unavailable(cause).Template)
	assert.Equal(t, "withCode", responder.ServerError(cause).Template)
}
