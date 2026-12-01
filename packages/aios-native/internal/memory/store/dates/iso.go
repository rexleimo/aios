// Copyright 2011 the V8 project authors. All rights reserved.
// Adapted from V8 dateparser; BSD license and attribution in LICENSE.
package dates

// isoPrefix 保留已消耗的日期分量。只有读到 T 后才禁止退回旧式语法。
func isoPrefix(s *scanner, d *dayComposer, t *timeComposer, z *zoneComposer) token {
	if s.peek.sign() {
		sign := s.next()
		if !s.peek.fixed(6) {
			return sign
		}
		year := s.next().n
		if sign.kind == '-' && year == 0 {
			return sign
		}
		if sign.kind == '-' {
			year = -year
		}
		d.add(year)
	} else if s.peek.fixed(4) {
		d.add(s.next().n)
	} else {
		return s.next()
	}
	if s.skip('-') {
		if !s.peek.fixed(2) || !between(s.peek.n, 1, 12) {
			return s.next()
		}
		d.add(s.next().n)
		if s.skip('-') {
			if !s.peek.fixed(2) || !between(s.peek.n, 1, 31) {
				return s.next()
			}
			d.add(s.next().n)
		}
	}
	if s.peek.kind != 't' {
		if s.peek.kind != 0 {
			return s.next()
		}
	} else {
		s.next()
		invalid := token{kind: '!'}
		if !s.peek.fixed(2) || !between(s.peek.n, 0, 24) {
			return invalid
		}
		midnight := s.peek.n == 24
		t.add(s.next().n)
		if !s.skip(':') || !s.peek.fixed(2) || !between(s.peek.n, 0, 59) || midnight && s.peek.n > 0 {
			return invalid
		}
		t.add(s.next().n)
		if s.skip(':') {
			if !s.peek.fixed(2) || !between(s.peek.n, 0, 59) || midnight && s.peek.n > 0 {
				return invalid
			}
			t.add(s.next().n)
			if s.skip('.') {
				if s.peek.kind != '0' || midnight && s.peek.n > 0 {
					return invalid
				}
				t.add(milliseconds(s.next()))
			}
		}
		if s.peek.z() {
			s.next()
			z.set(0)
		} else if s.peek.sign() {
			z.sign = 1
			if s.next().kind == '-' {
				z.sign = -1
			}
			if s.peek.fixed(4) {
				n := s.next().n
				if !between(n/100, 0, 23) || !between(n%100, 0, 59) {
					return invalid
				}
				z.hour, z.minute = n/100, n%100
			} else {
				if !s.peek.fixed(2) || !between(s.peek.n, 0, 23) {
					return invalid
				}
				z.hour = s.next().n
				if !s.skip(':') || !s.peek.fixed(2) || !between(s.peek.n, 0, 59) {
					return invalid
				}
				z.minute = s.next().n
			}
		}
		if s.peek.kind != 0 {
			return invalid
		}
	}
	if z.hour == -1 && len(t.values) == 0 {
		z.set(0)
	}
	d.iso = true
	return token{}
}
