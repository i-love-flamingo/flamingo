package prefixrouter

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"flamingo.me/dingo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"flamingo.me/flamingo/v3/framework"
	"flamingo.me/flamingo/v3/framework/config"
	"flamingo.me/flamingo/v3/framework/flamingo"
	"flamingo.me/flamingo/v3/framework/web"
)

type (
	cartRoutes struct{ area *config.Area }

	cartModule struct{}

	portSpy chan string
)

func (r *cartRoutes) Inject(area *config.Area) { r.area = area }

func (r *cartRoutes) Routes(registry *web.RouterRegistry) {
	serve := func(name string) web.Action {
		return func(context.Context, *web.Request) web.Result {
			return &web.Response{Header: http.Header{"X-Route": []string{name}}}
		}
	}

	registry.MustRoute("/cart", "cart")
	registry.HandleAny("cart", serve(r.area.Name+" cart"))
	registry.HandleAny(web.FlamingoNotfound, serve("not found"))
}

func (cartModule) Configure(injector *dingo.Injector) { web.BindRoutes(injector, new(cartRoutes)) }

func (s portSpy) Dispatch(_ context.Context, event flamingo.Event) {
	if started, ok := event.(*flamingo.ServerStartEvent); ok {
		s <- started.Port
	}
}

func TestBasePathIsRemovedOnce(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write := func(area, content string) {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, area), 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(dir, area, "config.yaml"), []byte(content), 0o600))
	}
	write("", "flamingo.router.path: /shop\n")
	write("en", "flamingo.router.path: /en\n")
	// this area has a host prefix only and inherits the base path /shop
	write("hosted", "flamingo.router.host: example.com\n")

	write("german", "flamingo.router.host: example.org\nflamingo.router.path: /de\n")

	root := config.NewArea(
		"root",
		[]dingo.Module{new(framework.InitModule), cartModule{}},
		config.NewArea("en", nil),
		config.NewArea("hosted", nil),
		config.NewArea("german", nil),
	)
	require.NoError(t, config.Load(root, dir))

	started := make(portSpy, 1)
	module := &Module{logger: flamingo.NullLogger{}, eventRouter: started}
	addr := "127.0.0.1:0"

	go module.serve(root, http.NewServeMux(), &addr, nil, nil, nil)(nil, nil)

	port := <-started

	t.Cleanup(func() { module.Notify(context.Background(), &flamingo.ShutdownEvent{}) })

	get := func(host, path string) string {
		request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:"+port+path, nil)
		require.NoError(t, err)

		request.Host = host

		response, err := http.DefaultClient.Do(request)
		require.NoError(t, err)
		require.NoError(t, response.Body.Close())

		return response.Header.Get("X-Route")
	}

	assert.Equal(t, "root/en cart", get("localhost", "/en/cart"))
	assert.Equal(t, "not found", get("localhost", "/en/en/cart"))
	assert.Equal(t, "root cart", get("localhost", "/shop/cart"))
	assert.Equal(t, "not found", get("localhost", "/shop/shop/cart"))
	assert.Equal(t, "root/hosted cart", get("example.com", "/shop/cart"), "the inherited base path")
	assert.Equal(t, "root/hosted cart", get("example.com", "/cart"))
	assert.Equal(t, "root/german cart", get("example.org", "/de/cart"))
	assert.Equal(t, "not found", get("example.org", "/de/de/cart"), "a prefix with host and path")
}
