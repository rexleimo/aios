package dates

import (
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // TZ must work in installed Windows binaries without GOROOT.

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/dates/zonerules"
)

var systemLocation = zonerules.SystemLocation

func namedLocation(name string) (*time.Location, error) {
	if loc, ok := zonerules.Load(name); ok {
		return loc, nil
	}
	return time.LoadLocation(name)
}

func localLocation() *time.Location {
	if name, set := os.LookupEnv("TZ"); set {
		windows := runtime.GOOS == "windows"
		if name == "" {
			if windows {
				return systemLocation()
			}
			return time.UTC
		}
		if !windows {
			name = strings.TrimPrefix(name, ":")
		}
		// 三字母 ICU 别名属于 Windows；带斜线的旧 IANA 链接两端仍兼容。
		if alias := icuAliases[name]; alias != "" && (windows || strings.Contains(name, "/")) {
			name = alias
		}
		if !windows && strings.HasPrefix(name, "/") {
			return unixZoneFile(name)
		}
		if !windows {
			if loc := zonerules.UnixShortLocation(name, time.Now()); loc != nil {
				return loc
			}
		}
		if windows || name != "Local" {
			if loc, err := namedLocation(name); err == nil {
				return loc
			}
		}
		if windows {
			if loc := customGMT(name); loc != nil {
				return loc
			}
		} else if loc := unixTZOffset(name); loc != nil {
			return loc
		}
		// Node 将该平台无法识别的 TZ 标识符退回 UTC。
		return time.UTC
	}
	return systemLocation()
}

var unixHours = regexp.MustCompile(`^(?:[A-Za-z]{3,}|<[A-Za-z]{3,}>)([+-]?)([0-9]{1,2})$`)

// Unix Node 的宿主 TZ 回退只接受整小时，正号向西，小时按 libc 上限截为 24。
// 分钟、秒、紧凑偏移和显式 DST 规则不能借用 Windows ICU 的 GMT 语法。
func unixTZOffset(name string) *time.Location {
	parts := unixHours.FindStringSubmatch(name)
	if parts == nil {
		return nil
	}
	hours, _ := strconv.Atoi(parts[2])
	offset := -min(hours, 24) * 3600
	if parts[1] == "-" {
		offset = -offset
	}
	return time.FixedZone(name, offset)
}

// 绝对 TZ 文件在 Node 中提供宿主标准偏移，不作为 ICU 的完整 IANA 标识符。
// 使用公开 TZif 读取与 ZoneBounds/IsDST 找标准偏移，不复制 Go 私有解析器。
func unixZoneFile(name string) *time.Location {
	data, err := os.ReadFile(name)
	if err != nil {
		return time.UTC
	}
	loc, err := time.LoadLocationFromTZData(name, data)
	if err != nil {
		return time.UTC
	}
	standard := time.Now().In(loc)
	for standard.IsDST() {
		start, _ := standard.ZoneBounds()
		if start.IsZero() {
			return time.UTC
		}
		standard = start.Add(-time.Nanosecond).In(loc)
	}
	_, offset := standard.Zone()
	return time.FixedZone(name, offset)
}

// ICU's legacy zone aliases supplement IANA's names. Data source and Unicode
// license: icu4c/source/tools/tzcode/icuzones, recorded in zonerules/data/LICENSE.
var icuAliases = map[string]string{
	"ACT": "Australia/Darwin", "AET": "Australia/Sydney", "AGT": "America/Argentina/Buenos_Aires",
	"ART": "Africa/Cairo", "AST": "America/Anchorage", "BET": "America/Sao_Paulo",
	"BST": "Asia/Dhaka", "CAT": "Africa/Maputo", "CNT": "America/St_Johns",
	"CST": "America/Chicago", "CTT": "Asia/Shanghai", "EAT": "Africa/Addis_Ababa",
	"ECT": "Europe/Paris", "IET": "America/Indiana/Indianapolis", "IST": "Asia/Kolkata",
	"JST": "Asia/Tokyo", "MIT": "Pacific/Apia", "NET": "Asia/Yerevan",
	"NST": "Pacific/Auckland", "PLT": "Asia/Karachi", "PNT": "America/Phoenix",
	"PRT": "America/Puerto_Rico", "PST": "America/Los_Angeles", "SST": "Pacific/Guadalcanal",
	"VST": "Asia/Ho_Chi_Minh", "US/Pacific-New": "America/Los_Angeles",
	"Canada/East-Saskatchewan": "America/Regina",
}

// ICU 自定义 GMT 偏移的正号向东，与 POSIX TZ 的符号相反。
func customGMT(name string) *time.Location {
	if len(name) < 5 || !strings.EqualFold(name[:3], "GMT") || name[3] != '+' && name[3] != '-' {
		return nil
	}
	parts := strings.Split(name[4:], ":")
	if len(parts) > 3 {
		return nil
	}
	for _, part := range parts {
		if len(part) == 0 {
			return nil
		}
		for _, c := range part {
			if !digit(c) {
				return nil
			}
		}
	}
	var hour, minute, second int
	if len(parts) == 1 {
		part := parts[0]
		if len(part) > 6 {
			return nil
		}
		n, _ := strconv.Atoi(part)
		switch len(part) {
		case 1, 2:
			hour = n
		case 3, 4:
			hour, minute = n/100, n%100
		case 5, 6:
			hour, minute, second = n/10000, n/100%100, n%100
		}
	} else {
		if len(parts[0]) > 2 || len(parts[1]) != 2 || len(parts) == 3 && len(parts[2]) != 2 {
			return nil
		}
		hour, _ = strconv.Atoi(parts[0])
		minute, _ = strconv.Atoi(parts[1])
		if len(parts) == 3 {
			second, _ = strconv.Atoi(parts[2])
		}
	}
	if hour > 23 || minute > 59 || second > 59 {
		return nil
	}
	offset := hour*3600 + minute*60 + second
	if name[3] == '-' {
		offset = -offset
	}
	return time.FixedZone(name, offset)
}

// localUTC 采用 ECMAScript compatible 消歧：重叠取较早时刻，缺口向前平移。
// Go time.Date 对缺口和重叠不保证选哪一侧，因此显式比较邻近偏移。
func localUTC(wall time.Time) time.Time {
	loc := localLocation()
	offsets := map[int]bool{}
	for hours := -48; hours <= 48; hours += 6 {
		_, offset := wall.Add(time.Duration(hours) * time.Hour).In(loc).Zone()
		offsets[offset] = true
	}
	var exact, after time.Time
	var delta time.Duration
	for offset := range offsets {
		candidate := wall.Add(-time.Duration(offset) * time.Second)
		local := candidate.In(loc)
		actual := time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), local.Minute(), local.Second(), local.Nanosecond(), time.UTC)
		shift := actual.Sub(wall)
		if shift == 0 && (exact.IsZero() || candidate.Before(exact)) {
			exact = candidate
		}
		if shift > 0 && (after.IsZero() || shift < delta) {
			after, delta = candidate, shift
		}
	}
	if !exact.IsZero() {
		return exact
	}
	return after
}
