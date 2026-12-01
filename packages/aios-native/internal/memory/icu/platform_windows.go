package icu

import (
	"fmt"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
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
	handles := map[string]windows.Handle{}
	acquired := []uintptr{}
	success := false
	defer func() {
		if !success {
			for i := len(acquired) - 1; i >= 0; i-- {
				windows.FreeLibrary(windows.Handle(acquired[i]))
			}
		}
	}()
	for _, role := range []string{"data", "common", "i18n"} {
		handle, err := windows.LoadLibraryEx(bundle.files[role], 0, windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_DEFAULT_DIRS)
		if err != nil {
			return nil, fmt.Errorf("ICU %s public library (and adjacent dependencies/VC runtime): %w", role, err)
		}
		handles[role] = handle
		acquired = append(acquired, uintptr(handle))
	}
	lookup := func(name string) (uintptr, error) {
		role := "common"
		if name == "ulocdata_getCLDRVersion" || name == "ucol_open" || name == "ucol_strcoll" || name == "ucol_close" {
			role = "i18n"
		}
		return windows.GetProcAddress(handles[role], name+bundle.suffix)
	}
	if err := validateICU(func(name string, version *byte, status *int32) error {
		address, err := lookup(name)
		if err != nil {
			return err
		}
		if name == "u_getVersion" || name == "u_getUnicodeVersion" {
			syscall.SyscallN(address, uintptr(unsafe.Pointer(version)))
		} else {
			syscall.SyscallN(address, uintptr(unsafe.Pointer(version)), uintptr(unsafe.Pointer(status)))
		}
		return nil
	}); err != nil {
		return nil, err
	}
	names := []string{"ubrk_open", "ubrk_first", "ubrk_next", "ubrk_getRuleStatus", "ubrk_close", "u_strToLower", "ucol_open", "ucol_strcoll", "ucol_close", "u_getVersion", "uloc_getDefault"}
	procedures := make([]uintptr, len(names))
	for i, name := range names {
		procedures[i], err = lookup(name)
		if err != nil {
			return nil, fmt.Errorf("ICU public symbol %s: %w", name, err)
		}
	}
	p := make([]func(...uintptr) (uintptr, uintptr, error), len(procedures))
	for i, address := range procedures {
		p[i] = func(args ...uintptr) (uintptr, uintptr, error) {
			a, b, e := syscall.SyscallN(address, args...)
			return a, b, e
		}
	}
	localeAddress, _, _ := p[10]()
	locale := []byte{0}
	if localeAddress != 0 {
		locale = make([]byte, 256)
		terminated := false
		// 把 C 的静态字符串复制到 Go 所有的缓冲区；不把整数伪装成 Go 指针。
		for i := range locale {
			var copied uintptr
			if err := windows.ReadProcessMemory(windows.CurrentProcess(), localeAddress+uintptr(i), &locale[i], 1, &copied); err != nil || copied != 1 {
				return nil, fmt.Errorf("ICU default locale memory: %v", err)
			}
			if locale[i] == 0 {
				locale = locale[:i+1]
				terminated = true
				break
			}
		}
		if !terminated {
			return nil, fmt.Errorf("ICU default locale exceeds 255 bytes")
		}
	}
	api := &bindings{
		wordOpen: func(kind int32, locale *byte, text *uint16, length int32, status *int32) uintptr {
			r, _, _ := p[0](uintptr(kind), uintptr(unsafe.Pointer(locale)), uintptr(unsafe.Pointer(text)), uintptr(length), uintptr(unsafe.Pointer(status)))
			return r
		},
		first:     func(h uintptr) int32 { r, _, _ := p[1](h); return int32(r) },
		next:      func(h uintptr) int32 { r, _, _ := p[2](h); return int32(r) },
		status:    func(h uintptr) int32 { r, _, _ := p[3](h); return int32(r) },
		wordClose: func(h uintptr) { p[4](h) },
		lower: func(dst *uint16, capacity int32, src *uint16, length int32, locale *byte, status *int32) int32 {
			r, _, _ := p[5](uintptr(unsafe.Pointer(dst)), uintptr(capacity), uintptr(unsafe.Pointer(src)), uintptr(length), uintptr(unsafe.Pointer(locale)), uintptr(unsafe.Pointer(status)))
			return int32(r)
		},
		colOpen: func(locale *byte, status *int32) uintptr {
			r, _, _ := p[6](uintptr(unsafe.Pointer(locale)), uintptr(unsafe.Pointer(status)))
			return r
		},
		compare: func(h uintptr, a *uint16, al int32, b *uint16, bl int32) int32 {
			r, _, _ := p[7](h, uintptr(unsafe.Pointer(a)), uintptr(al), uintptr(unsafe.Pointer(b)), uintptr(bl))
			return int32(r)
		},
		colClose:      func(h uintptr) { p[8](h) },
		version:       func(v *byte) { p[9](uintptr(unsafe.Pointer(v))) },
		defaultLocale: func() *byte { return &locale[0] },
	}
	libraries[directory] = &loadedLibrary{api: api, handles: acquired}
	success = true
	return api, nil
}
