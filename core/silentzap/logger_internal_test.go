package silentzap

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"flamingo.me/flamingo/v3/framework/flamingo"
)

func TestSilentLogger_KeepsOneArea(t *testing.T) {
	t.Parallel()

	core, logs := observer.New(zapcore.DebugLevel)
	root := (&SilentLogger{Logger: zap.New(core)}).
		WithField(flamingo.LogKeyArea, "root").
		WithField("first", "1")

	root.WithField(flamingo.LogKeyArea, "child").Info("with field")
	root.WithFields(map[flamingo.LogKey]interface{}{flamingo.LogKeyArea: "other", "second": "2"}).Info("with fields")
	root.Info("root")

	for message, want := range map[string]map[string]interface{}{
		"with field":  {"area": "child", "first": "1"},
		"with fields": {"area": "other", "first": "1", "second": "2"},
		"root":        {"area": "root", "first": "1"},
	} {
		entries := logs.FilterMessage(message).All()
		if assert.Len(t, entries, 1) {
			assert.Equal(t, want, entries[0].ContextMap(), message)
			assert.Len(t, entries[0].Context, len(want), "%s: a key appears twice", message)
		}
	}
}
