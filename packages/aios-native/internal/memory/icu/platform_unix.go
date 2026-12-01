//go:build linux || darwin

package icu

import (
	"fmt"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
)

var cacheMu sync.Mutex
var libraries = map[string]*loadedLibrary{}

func load(directory string) (*bindings, error) {
	directory, err := libraryDirectory(directory)
	if err != nil {
		return nil, err
	}
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if library := libraries[directory]; library != nil {
		return library.api, nil
	}
	bundle, err := readBundle(directory)
	if err != nil {
		return nil, err
	}
	handles := map[string]uintptr{}
	acquired := []uintptr{}
	success := false
	defer func() {
		if !success {
			for i := len(acquired) - 1; i >= 0; i-- {
				purego.Dlclose(acquired[i])
			}
		}
	}()
	// ELF 不自动在绝对库路径旁找依赖；先装有匹配 SONAME 的数据，再装 common/i18n。
	for _, role := range []string{"data", "common", "i18n"} {
		handle, err := purego.Dlopen(bundle.files[role], purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return nil, fmt.Errorf("ICU %s public library: %w", role, err)
		}
		handles[role] = handle
		acquired = append(acquired, handle)
	}
	if err := validateICU(func(name string, version *byte, status *int32) error {
		library := handles["common"]
		if name == "ulocdata_getCLDRVersion" {
			library = handles["i18n"]
		}
		address, err := purego.Dlsym(library, name+bundle.suffix)
		if err != nil {
			return err
		}
		if name == "u_getVersion" || name == "u_getUnicodeVersion" {
			var function func(*byte)
			purego.RegisterFunc(&function, address)
			function(version)
		} else {
			var function func(*byte, *int32)
			purego.RegisterFunc(&function, address)
			function(version, status)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	api, err := bindLibraries(handles["common"], handles["i18n"], bundle.suffix)
	if err != nil {
		return nil, err
	}
	libraries[directory] = &loadedLibrary{api: api, handles: acquired}
	success = true
	return api, nil
}

func bindLibraries(common, i18n uintptr, suffix string) (*bindings, error) {
	api := &bindings{}
	entries := []struct {
		name     string
		function any
	}{
		{"ubrk_open", &api.wordOpen}, {"ubrk_first", &api.first},
		{"ubrk_next", &api.next}, {"ubrk_getRuleStatus", &api.status},
		{"ubrk_close", &api.wordClose}, {"u_strToLower", &api.lower},
		{"ucol_open", &api.colOpen}, {"ucol_strcoll", &api.compare},
		{"ucol_close", &api.colClose}, {"u_getVersion", &api.version},
		{"uloc_getDefault", &api.defaultLocale},
	}
	for _, entry := range entries {
		library := common
		if strings.HasPrefix(entry.name, "ucol_") {
			library = i18n
		}
		address, err := purego.Dlsym(library, entry.name+suffix)
		if err != nil {
			return nil, fmt.Errorf("ICU public symbol %s%s: %w", entry.name, suffix, err)
		}
		purego.RegisterFunc(entry.function, address)
	}
	return api, nil
}
