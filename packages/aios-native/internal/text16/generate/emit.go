package main

import (
	"fmt"
	"go/format"
	"sort"
	"strconv"
	"strings"
)

const generatedHeader = "// Code generated from pinned Unicode data by text16/generate. DO NOT EDIT.\n// Unicode data license and source hashes: notices/.\n\npackage ucd17\n\n"

func spans(bits []bool) [][2]rune {
	out := [][2]rune{}
	start := -1
	for i := 0; i <= len(bits); i++ {
		present := i < len(bits) && bits[i]
		if present && start < 0 {
			start = i
		}
		if !present && start >= 0 {
			out = append(out, [2]rune{rune(start), rune(i - 1)})
			start = -1
		}
	}
	return out
}

func rangeSource(name string, bits []bool) string {
	var out strings.Builder
	fmt.Fprintf(&out, "var %s = [...]span{\n", name)
	for i, span := range spans(bits) {
		fmt.Fprintf(&out, "{0x%X, 0x%X},", span[0], span[1])
		if i%4 == 3 {
			out.WriteByte('\n')
		} else {
			out.WriteByte(' ')
		}
	}
	out.WriteString("\n}\n\n")
	return out.String()
}

func mappingSource(name string, mappings map[rune][]rune, perLine int) string {
	points := make([]rune, 0, len(mappings))
	for cp := range mappings {
		points = append(points, cp)
	}
	sort.Slice(points, func(i, j int) bool { return points[i] < points[j] })
	var lower strings.Builder
	fmt.Fprintf(&lower, "var %s = [...]mapping{\n", name)
	for i, cp := range points {
		fmt.Fprintf(&lower, "{0x%X, %s},", cp, strconv.QuoteToASCII(string(mappings[cp])))
		if i%perLine == perLine-1 {
			lower.WriteByte('\n')
		} else {
			lower.WriteByte(' ')
		}
	}
	lower.WriteString("\n}\n")
	return lower.String()
}
func emit(data *database, version string) (map[string][]byte, error) {
	sources := map[string]string{
		"version.gen.go":    fmt.Sprintf("const Version = %q\nconst FinalSigma rune = 0x%X\nconst FinalSigmaLower rune = 0x%X\n", version, data.finalSigma, data.finalLower),
		"categories.gen.go": rangeSource("letters", data.properties["letters"]) + rangeSource("numbers", data.properties["numbers"]) + rangeSource("punctuationSymbols", data.properties["punctuationSymbols"]),
		"context.gen.go":    rangeSource("cased", data.properties["cased"]) + rangeSource("ignorable", data.properties["ignorable"]),
		"scripts.gen.go":    rangeSource("cjkScripts", data.properties["cjkScripts"]) + rangeSource("unspacedScripts", data.properties["unspacedScripts"]),
		"lower.gen.go":      mappingSource("lower", data.lower, 4),
		"upper.gen.go":      mappingSource("upper", data.upper, 5),
	}
	out := map[string][]byte{}
	for name, source := range sources {
		formatted, err := format.Source([]byte(generatedHeader + source))
		if err != nil {
			return nil, fmt.Errorf("format generated %s: %w", name, err)
		}
		out[name] = formatted
	}
	return out, nil
}
