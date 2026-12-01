// Package ucd17 contains generated Unicode 17 data. The public semantic boundary
// is text16; this internal package cannot be imported by memory/ContextDB callers.
package ucd17

import "sort"

type span struct{ first, last rune }
type mapping struct {
	point rune
	value string
}

func member(r rune, ranges []span) bool {
	i := sort.Search(len(ranges), func(i int) bool { return ranges[i].last >= r })
	return i < len(ranges) && ranges[i].first <= r
}

func IsLetter(r rune) bool              { return member(r, letters[:]) }
func IsNumber(r rune) bool              { return member(r, numbers[:]) }
func IsCased(r rune) bool               { return member(r, cased[:]) }
func IsCaseIgnorable(r rune) bool       { return member(r, ignorable[:]) }
func IsCJKScript(r rune) bool           { return member(r, cjkScripts[:]) }
func IsUnspacedScript(r rune) bool      { return member(r, unspacedScripts[:]) }
func IsPunctuationOrSymbol(r rune) bool { return member(r, punctuationSymbols[:]) }

func LowerMapping(r rune) (string, bool) {
	i := sort.Search(len(lower), func(i int) bool { return lower[i].point >= r })
	if i < len(lower) && lower[i].point == r {
		return lower[i].value, true
	}
	return "", false
}

func UpperMapping(r rune) (string, bool) {
	i := sort.Search(len(upper), func(i int) bool { return upper[i].point >= r })
	if i < len(upper) && upper[i].point == r {
		return upper[i].value, true
	}
	return "", false
}
