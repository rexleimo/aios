package proxy

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// scutil exposes current SystemConfiguration proxy settings. It does not read
// Keychain or alter system trust/routing; its output never enters diagnostics.
func system() map[string]string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, "/usr/sbin/scutil", "--proxy").Output()
	values, fields := map[string]string{}, map[string]string{}
	if err != nil {
		return values
	}
	inExceptions := false
	for _, line := range strings.Split(string(data), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), " : ")
		if !ok {
			if strings.TrimSpace(line) == "}" {
				inExceptions = false
			}
			continue
		}
		if key == "ExceptionsList" {
			inExceptions = true
			continue
		}
		if inExceptions {
			values["no"] += "," + value
		} else {
			fields[key] = value
		}
	}
	for _, entry := range []struct{ field, scheme, prefix string }{{"HTTP", "http", "http://"}, {"HTTPS", "https", "http://"}, {"SOCKS", "socks", "http://"}} {
		if fields[entry.field+"Enable"] == "1" && fields[entry.field+"Proxy"] != "" {
			values[entry.scheme] = entry.prefix + fields[entry.field+"Proxy"] + ":" + fields[entry.field+"Port"]
		}
	}
	if fields["ExcludeSimpleHostnames"] == "1" {
		values["no"] += ",<local>"
	}
	return values
}
