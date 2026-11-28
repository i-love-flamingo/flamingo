package config

import (
	"flamingo.me/dingo"
)

type (
	// Module defines a dingo module which automatically binds provided config.
	// Normally this module is not included in your flamingo projects bootstrap.
	//
	// Its can be useful for testing dingo.Module that require certain configuration to be set before. E.g.:
	//
	// cfgModule := &config.Module{
	// 		Map: config.Map{
	// 			"redirects.useInRouter":       true,
	// 			"redirects.useInPrefixRouter": true,
	// 		},
	// 	}
	//
	// 	if err := dingo.TryModule(cfgModule, module); err != nil {
	// 		t.Error(err)
	// 	}
	Module struct {
		Map
	}
)

// Configure the Module
func (m *Module) Configure(injector *dingo.Injector) {
	for k, v := range m.Flat() {
		if v == nil {
			continue
		}
		injector.Bind(v).AnnotatedWith("config:" + k).ToInstance(v)
		bindStringList(injector, k, v)
	}
}

// bindStringList lets a []string field take a configured list. Dingo reads a slice field as a
// multibinding, so without a binding the field stays empty. A list with other entries is bound
// as an empty list, so that a child area does not take the list of its parent.
func bindStringList(injector *dingo.Injector, key string, value interface{}) {
	list, ok := value.(Slice)
	if !ok {
		return
	}

	entries := make([]string, 0, len(list))

	for _, item := range list {
		entry, ok := item.(string)
		if !ok {
			entries = []string{}

			break
		}

		entries = append(entries, entry)
	}

	injector.Bind(new([]string)).AnnotatedWith("config:" + key).ToInstance(entries)
}

// wrap to prevent the duplicated configuration issue
type testModule struct {
	Module
}

// TryModules evaluates flamingo modules to test cue config and dingo bindings
func TryModules(cm Map, modules ...dingo.Module) error {
	cfg := NewArea("test", modules)
	cfg.loadedConfig = cm
	if err := cfg.loadConfig(false, false); err != nil {
		return err
	}
	return dingo.TryModule(append([]dingo.Module{&testModule{Module: Module{Map: cfg.Configuration}}}, cfg.Modules...)...)
}
