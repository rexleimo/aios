// Copyright 2011 the V8 project authors. All rights reserved.
// Adapted from V8 dateparser; BSD license and attribution in zonerules/data/LICENSE.

// Package dates parses persisted JavaScript timestamps without a Node runtime.
package dates

import (
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Parse implements V8's ISO and legacy Date.parse grammar. Calendar days up to
// 31 overflow into the following month, as in JavaScript's MakeDay operation.
func Parse(raw string) (time.Time, bool) {
	s := newScanner(raw)
	d, t, z := dayComposer{}, timeComposer{}, newZone()
	next := isoPrefix(s, &d, &t, &z)
	if next.kind == '!' {
		return time.Time{}, false
	}
	readNumber := len(d.values) != 0
	for token := next; token.kind != 0; token = s.next() {
		switch token.kind {
		case '0':
			readNumber = true
			n := token.n
			if s.skip(':') {
				if s.skip(':') {
					if len(t.values) != 0 {
						return time.Time{}, false
					}
					t.add(n)
					t.add(0)
				} else {
					if !t.add(n) {
						return time.Time{}, false
					}
					s.skip('.')
				}
			} else if s.skip('.') && t.expecting(n) {
				t.add(n)
				if s.peek.kind != '0' {
					return time.Time{}, false
				}
				t.final(milliseconds(s.next()))
			} else if z.expecting(n) {
				z.minute = n
			} else if t.expecting(n) {
				t.final(n)
				if p := s.peek; p.kind != 0 && p.kind != ' ' && !p.z() && !p.sign() {
					return time.Time{}, false
				}
			} else {
				if !d.add(n) {
					return time.Time{}, false
				}
				s.skip('-')
			}
		case 'm', 'a', 'z', 't', 'w':
			if token.kind == 'a' && len(t.values) != 0 {
				t.ampm, t.hourOffset = true, token.n
			} else if token.kind == 'm' {
				d.month = token.n
				s.skip('-')
			} else if token.kind == 'z' && readNumber {
				z.set(token.n)
			} else if readNumber || s.peek.kind == '0' {
				return time.Time{}, false
			}
		case '+', '-':
			if z.utc() || len(t.values) != 0 {
				z.sign = 1
				if token.kind == '-' {
					z.sign = -1
				}
				n, length := 0, 0
				if s.peek.kind == '0' {
					v := s.next()
					n, length = v.n, v.length
				}
				readNumber = true
				if s.peek.symbol(':') {
					z.hour, z.minute = n, -1
				} else if length == 1 || length == 2 {
					z.hour, z.minute = n, 0
				} else if length == 3 || length == 4 {
					z.hour, z.minute = n/100, n%100
				} else {
					return time.Time{}, false
				}
			} else if readNumber {
				return time.Time{}, false
			}
		case ')':
			if readNumber {
				return time.Time{}, false
			}
		}
	}
	year, month, day, ok := d.write()
	if !ok {
		return time.Time{}, false
	}
	hour, minute, second, ms, ok := t.write()
	if !ok {
		return time.Time{}, false
	}
	offset, local, ok := z.offset()
	if !ok {
		return time.Time{}, false
	}
	wall := time.Date(year, time.Month(month), day, hour, minute, second, ms*int(time.Millisecond), time.UTC)
	if local {
		wall = localUTC(wall)
	} else {
		wall = wall.Add(-time.Duration(offset) * time.Second)
	}
	if wall.Before(time.UnixMilli(-8640000000000000)) || wall.After(time.UnixMilli(8640000000000000)) {
		return time.Time{}, false
	}
	return wall, true
}

type token struct {
	kind      byte
	n, length int
}

func (t token) symbol(c byte) bool { return t.kind == c }
func (t token) fixed(n int) bool   { return t.kind == '0' && t.length == n }
func (t token) sign() bool         { return t.kind == '+' || t.kind == '-' }
func (t token) z() bool            { return t.kind == 'z' && t.length == 1 && t.n == 0 }

type scanner struct {
	raw  []rune
	pos  int
	peek token
}

func newScanner(raw string) *scanner {
	s := &scanner{raw: []rune(raw)}
	s.peek = s.scan()
	return s
}

func (s *scanner) next() token {
	t := s.peek
	s.peek = s.scan()
	return t
}

func (s *scanner) skip(c byte) bool {
	if s.peek.symbol(c) {
		s.next()
		return true
	}
	return false
}

func whitespace(c rune) bool {
	return text16.IsSpace(c)
}

func digit(c rune) bool { return c >= '0' && c <= '9' }

func wordSpace(c rune) bool { return whitespace(c) && c != 0x2028 && c != 0x2029 }

func (s *scanner) scan() token {
	if s.pos >= len(s.raw) || s.raw[s.pos] == 0 {
		return token{}
	}
	start := s.pos
	c := s.raw[s.pos]
	if digit(c) {
		for s.pos < len(s.raw) && s.raw[s.pos] == '0' {
			s.pos++
		}
		n, significant := 0, 0
		for s.pos < len(s.raw) && digit(s.raw[s.pos]) {
			if significant < 9 {
				n = n*10 + int(s.raw[s.pos]-'0')
			}
			significant++
			s.pos++
		}
		return token{'0', n, s.pos - start}
	}
	if strings.ContainsRune(":-+.)", c) {
		s.pos++
		return token{byte(c), 0, 1}
	}
	if c >= 'A' && !wordSpace(c) {
		for s.pos < len(s.raw) && s.raw[s.pos] >= 'A' && !wordSpace(s.raw[s.pos]) {
			s.pos++
		}
		word := s.raw[start:s.pos]
		prefix := make([]rune, min(3, len(word)))
		for i := range prefix {
			prefix[i] = word[i]
			if prefix[i] >= 'A' && prefix[i] <= 'Z' {
				prefix[i] += 'a' - 'A'
			}
		}
		p := string(prefix)
		for i, month := range []string{"jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"} {
			if p == month {
				return token{'m', i + 1, len(word)}
			}
		}
		if len(word) <= 3 {
			switch p {
			case "am":
				return token{'a', 0, len(word)}
			case "pm":
				return token{'a', 12, len(word)}
			case "t":
				return token{'t', 0, 1}
			}
			if offset, ok := map[string]int{"ut": 0, "utc": 0, "z": 0, "gmt": 0, "cdt": -5, "cst": -6, "edt": -4, "est": -5, "mdt": -6, "mst": -7, "pdt": -7, "pst": -8}[p]; ok {
				return token{'z', offset, len(word)}
			}
		}
		return token{'w', 0, len(word)}
	}
	s.pos++
	if whitespace(c) {
		return token{' ', 0, 1}
	}
	if c == '(' {
		balance := 1
		for s.pos < len(s.raw) && s.raw[s.pos] != 0 && balance > 0 {
			switch s.raw[s.pos] {
			case '(':
				balance++
			case ')':
				balance--
			}
			s.pos++
		}
	}
	return token{'?', 0, 1}
}

func milliseconds(t token) int {
	n, length := t.n, t.length
	if length < 3 {
		for ; length < 3; length++ {
			n *= 10
		}
	} else {
		for length = min(length, 9); length > 3; length-- {
			n /= 10
		}
	}
	return n
}
