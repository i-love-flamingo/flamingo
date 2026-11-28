package zap_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	uberZap "go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"flamingo.me/flamingo/v3/core/zap"
	"flamingo.me/flamingo/v3/framework/flamingo"
)

func TestLogger_KeepsOneArea(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		options []zap.Option
		areaKey string
	}{
		"area key":    {areaKey: "area"},
		"renamed key": {options: []zap.Option{zap.WithFieldMap(map[string]string{"area": "context"})}, areaKey: "context"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			core, logs := observer.New(zapcore.DebugLevel)
			root := zap.NewLogger(uberZap.New(core), test.options...).
				WithField(flamingo.LogKeyArea, "root").
				WithField("first", "1")

			root.WithField(flamingo.LogKeyArea, "child").Info("with field")
			root.WithFields(map[flamingo.LogKey]interface{}{flamingo.LogKeyArea: "other", "second": "2"}).Info("with fields")
			root.Info("root")

			for message, want := range map[string]map[string]interface{}{
				"with field":  {test.areaKey: "child", "first": "1"},
				"with fields": {test.areaKey: "other", "first": "1", "second": "2"},
				"root":        {test.areaKey: "root", "first": "1"},
			} {
				entries := logs.FilterMessage(message).All()
				if assert.Len(t, entries, 1) {
					assert.Equal(t, want, entries[0].ContextMap(), message)
					assert.Len(t, entries[0].Context, len(want), "%s: a key appears twice", message)
				}
			}
		})
	}
}
