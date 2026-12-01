package zonerules

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var systemZoneRoots = []string{"/usr/share/zoneinfo", "/usr/share/lib/zoneinfo", "/usr/lib/locale/TZ", "/var/db/timezone/zoneinfo"}

// SystemLocation uses an OS-provided IANA identity, never a zone abbreviation.
// Unnamed/custom files and conflicting metadata retain the original Go Local.
func SystemLocation() *time.Location {
	if loc := systemNamedLocation("/etc/localtime", "/etc/timezone", systemZoneRoots); loc != nil {
		return loc
	}
	return time.Local
}

func systemNamedLocation(localFile, identityFile string, roots []string) *time.Location {
	canonical, err := filepath.EvalSymlinks(localFile)
	if err != nil {
		return nil
	}
	rawIdentity, _ := os.ReadFile(identityFile)
	identity := strings.TrimSpace(string(rawIdentity))
	for _, root := range roots {
		resolved, err := filepath.EvalSymlinks(root)
		if err != nil {
			continue
		}
		relative, err := filepath.Rel(resolved, canonical)
		if err != nil || relative == "." || !filepath.IsLocal(relative) {
			continue
		}
		name := filepath.ToSlash(relative)
		if _, ok := archive().files[name]; ok {
			// 路径给出明确身份；别名须指向同一 OS 文件，冲突元数据不覆盖 Local。
			if identity != "" && identity != name && !sameSystemFile(canonical, identity, roots) {
				return nil
			}
			return systemProjectedLocation(name, localFile)
		}
	}
	if _, ok := archive().files[identity]; ok {
		// 复制的 localtime 没有路径身份，必须由明确 ID 和宿主 TZif 字节共同确认。
		localData, err := os.ReadFile(localFile)
		if err != nil || len(localData) == 0 {
			return nil
		}
		for _, root := range roots {
			data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(identity)))
			if err == nil && bytes.Equal(localData, data) {
				return systemProjectedLocation(identity, localFile)
			}
		}
	}
	return nil
}

func sameSystemFile(localFile, identity string, roots []string) bool {
	if _, ok := archive().files[identity]; !ok {
		return false
	}
	localInfo, err := os.Stat(localFile)
	if err != nil {
		return false
	}
	for _, root := range roots {
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(identity)))
		if err == nil && os.SameFile(localInfo, info) {
			return true
		}
	}
	return false
}

func systemProjectedLocation(name, hostFile string) *time.Location {
	if raw, err := os.ReadFile(hostFile); err == nil {
		if loc := shortLocation(name, time.Now(), raw); loc != nil {
			return loc
		}
	}
	loc, _ := Load(name)
	return loc
}

// UnixShortLocation applies ICU's host detector guard to the supplied identity.
// Only an admitted name and its explicit OS file can supply host standard bias.
// Missing/unreadable evidence leaves the existing named/fallback path in charge.
func UnixShortLocation(name string, hostClock time.Time) *time.Location {
	if len(name) < 3 || len(name) > 4 {
		return nil
	}
	if _, ok := archive().files[name]; !ok {
		return nil
	}
	for _, root := range systemZoneRoots {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err == nil {
			return shortLocation(name, hostClock, raw)
		}
	}
	return nil
}

func shortLocation(name string, hostClock time.Time, hostData []byte) *time.Location {
	raw, known := nominalRaw(name, hostClock)
	if !known {
		return nil
	}
	offset, ok := hostStandardOffset(name, hostData, hostClock)
	if !ok || offset == raw {
		return nil
	}
	return time.FixedZone(name, offset)
}

func hostStandardOffset(name string, raw []byte, hostClock time.Time) (int, bool) {
	loc, err := time.LoadLocationFromTZData(name, raw)
	if err != nil {
		return 0, false
	}
	standard := hostClock.In(loc)
	for standard.IsDST() {
		start, _ := standard.ZoneBounds()
		if start.IsZero() {
			return 0, false
		}
		previous := start.Add(-time.Nanosecond).In(loc)
		if !previous.Before(standard) {
			return 0, false
		}
		standard = previous
	}
	_, offset := standard.Zone()
	return offset, true
}
