package proxy

import (
	"strings"

	"golang.org/x/sys/windows/registry"
)

func system() map[string]string {
	values := map[string]string{}
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		return values
	}
	defer key.Close()
	enabled, _, err := key.GetIntegerValue("ProxyEnable")
	if err != nil || enabled == 0 {
		return values
	}
	server, _, _ := key.GetStringValue("ProxyServer")
	if server == "" {
		return values
	}
	overrides, _, _ := key.GetStringValue("ProxyOverride")
	values["no"] = overrides
	if !strings.Contains(server, "=") {
		for _, scheme := range []string{"http", "https", "ftp"} {
			values[scheme] = "http://" + server
		}
		return values
	}
	for _, item := range strings.Split(server, ";") {
		scheme, address, ok := strings.Cut(item, "=")
		if ok && address != "" {
			if !strings.Contains(address, "://") {
				address = "http://" + address
			}
			values[scheme] = address
		}
	}
	return values
}
