// Copyright 2011 the V8 project authors. All rights reserved.
// Adapted from V8 dateparser; BSD license and attribution in LICENSE.
package dates

type dayComposer struct {
	values []int
	month  int
	iso    bool
}

func between(n, low, high int) bool { return n >= low && n <= high }
func (d *dayComposer) add(n int) bool {
	if len(d.values) == 3 {
		return false
	}
	d.values = append(d.values, n)
	return true
}

func (d *dayComposer) write() (year, month, day int, ok bool) {
	if len(d.values) == 0 {
		return
	}
	// V8 先补齐再判顺序；单个数字也可能是月份或年份。
	for len(d.values) < 3 {
		d.values = append(d.values, 1)
	}
	a, b, c := d.values[0], d.values[1], d.values[2]
	if d.month == 0 {
		if d.iso || !between(a, 1, 31) {
			year, month, day = a, b, c
		} else {
			month, day, year = a, b, c
		}
	} else {
		month = d.month
		if !between(a, 1, 31) {
			year, day = a, b
		} else {
			day, year = a, b
		}
	}
	if !d.iso {
		if between(year, 0, 49) {
			year += 2000
		} else if between(year, 50, 99) {
			year += 1900
		}
	}
	ok = between(month, 1, 12) && between(day, 1, 31)
	return
}

type timeComposer struct {
	values     []int
	hourOffset int
	ampm       bool
}

func (t *timeComposer) add(n int) bool {
	if len(t.values) == 4 {
		return false
	}
	t.values = append(t.values, n)
	return true
}
func (t *timeComposer) final(n int) bool {
	if !t.add(n) {
		return false
	}
	for len(t.values) < 4 {
		t.values = append(t.values, 0)
	}
	return true
}
func (t *timeComposer) expecting(n int) bool {
	return (len(t.values) == 1 || len(t.values) == 2) && between(n, 0, 59) || len(t.values) == 3 && between(n, 0, 999)
}
func (t *timeComposer) write() (hour, minute, second, ms int, ok bool) {
	for len(t.values) < 4 {
		t.values = append(t.values, 0)
	}
	hour, minute, second, ms = t.values[0], t.values[1], t.values[2], t.values[3]
	if t.ampm {
		if !between(hour, 0, 12) {
			return
		}
		hour = hour%12 + t.hourOffset
	}
	ok = between(hour, 0, 23) && between(minute, 0, 59) && between(second, 0, 59) && between(ms, 0, 999) || hour == 24 && minute == 0 && second == 0 && ms == 0
	return
}

type zoneComposer struct {
	sign, hour, minute int
}

func newZone() zoneComposer { return zoneComposer{0, -1, -1} }
func (z *zoneComposer) set(offset int) {
	z.sign, z.hour, z.minute = 1, offset, 0
	if offset < 0 {
		z.sign, z.hour = -1, -offset
	}
}
func (z *zoneComposer) utc() bool { return z.hour == 0 && z.minute == 0 }
func (z *zoneComposer) expecting(n int) bool {
	return z.hour != -1 && z.minute == -1 && between(n, 0, 59)
}
func (z *zoneComposer) offset() (seconds int, local, ok bool) {
	if z.sign == 0 {
		return 0, true, true
	}
	// 保留 V8 的无符号 32 位运算，再检查 Smi 边界。
	total := uint32(max(0, z.hour))*3600 + uint32(max(0, z.minute))*60
	if total > 2147483647 {
		return 0, false, false
	}
	return int(total) * z.sign, false, true
}
