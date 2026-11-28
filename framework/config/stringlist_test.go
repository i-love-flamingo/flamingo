package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"flamingo.me/dingo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"flamingo.me/flamingo/v3/framework/config"
)

type lists struct {
	Names []string     `inject:"config:probe.names"`
	Empty []string     `inject:"config:probe.empty"`
	Mixed []string     `inject:"config:probe.mixed"`
	Slice config.Slice `inject:"config:probe.names"`
}

func TestStringListInjection(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write := func(path, content string) {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	write(filepath.Join(dir, "config.yaml"), "probe: {names: [a, b], empty: [], mixed: [c, d]}\n")
	write(filepath.Join(dir, "child", "config.yaml"), "probe: {names: [e], mixed: [f, 1]}\n")

	child := config.NewArea("child", nil)
	root := config.NewArea("root", nil, child)
	require.NoError(t, config.Load(root, dir))

	inject := func(area *config.Area) lists {
		injector, err := area.GetInitializedInjector()
		require.NoError(t, err)

		var got lists

		require.NoError(t, injector.RequestInjection(&got))

		return got
	}

	got := inject(root)
	assert.Equal(t, []string{"a", "b"}, got.Names)
	assert.Equal(t, []string{}, got.Empty)
	assert.Equal(t, []string{"c", "d"}, got.Mixed)
	assert.Equal(t, config.Slice{"a", "b"}, got.Slice)

	got = inject(child)
	assert.Equal(t, []string{"e"}, got.Names)
	assert.Equal(t, []string{}, got.Mixed, "a list that is not all strings must not take the parent's list")
}

func TestModuleStringListInjection(t *testing.T) {
	t.Parallel()

	injector, err := dingo.NewInjector(&config.Module{Map: config.Map{"probe.names": config.Slice{"a", "b"}}})
	require.NoError(t, err)

	var got struct {
		Names []string `inject:"config:probe.names"`
	}

	require.NoError(t, injector.RequestInjection(&got))
	assert.Equal(t, []string{"a", "b"}, got.Names)
}
