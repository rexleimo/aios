package main

import (
	"bufio"
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

const codePointCount = 0x110000

type database struct {
	lower                  map[rune][]rune
	upper                  map[rune][]rune
	properties             map[string][]bool
	finalSigma, finalLower rune
}

func lines(data []byte, visit func(int, string) error) error {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	line := 0
	for scanner.Scan() {
		line++
		if err := visit(line, scanner.Text()); err != nil {
			return fmt.Errorf("line %d: %w", line, err)
		}
	}
	return scanner.Err()
}

func point(text string) (rune, error) {
	value, err := strconv.ParseUint(text, 16, 32)
	if err != nil || value >= codePointCount {
		return 0, fmt.Errorf("invalid code point %q", text)
	}
	return rune(value), nil
}

func sequence(text string) ([]rune, error) {
	out := []rune{}
	for _, field := range strings.Fields(text) {
		r, err := point(field)
		if err != nil || r >= 0xd800 && r <= 0xdfff {
			return nil, fmt.Errorf("invalid mapping sequence %q", text)
		}
		out = append(out, r)
	}
	return out, nil
}

func bounds(text string) (rune, rune, error) {
	fields := strings.Split(text, "..")
	if len(fields) > 2 {
		return 0, 0, fmt.Errorf("invalid range %q", text)
	}
	first, err := point(fields[0])
	if err != nil {
		return 0, 0, err
	}
	last := first
	if len(fields) == 2 {
		last, err = point(fields[1])
	}
	if err != nil || last < first {
		return 0, 0, fmt.Errorf("invalid range %q", text)
	}
	return first, last, nil
}

func (d *database) unicodeData(data []byte) error {
	if d.upper == nil {
		d.upper = map[rune][]rune{}
	}
	previous := rune(-1)
	start := rune(-1)
	startName, category := "", ""
	err := lines(data, func(_ int, line string) error {
		fields := strings.Split(line, ";")
		if len(fields) != 15 {
			return fmt.Errorf("UnicodeData requires 15 fields")
		}
		cp, err := point(fields[0])
		if err != nil || cp <= previous {
			return fmt.Errorf("invalid or unordered UnicodeData point %q", fields[0])
		}
		previous = cp
		if strings.HasSuffix(fields[1], ", First>") {
			if start >= 0 {
				return fmt.Errorf("nested UnicodeData range")
			}
			start, startName, category = cp, strings.TrimSuffix(fields[1], ", First>"), fields[2]
			return nil
		}
		first := cp
		if start >= 0 {
			if fields[1] != startName+", Last>" || fields[2] != category {
				return fmt.Errorf("unclosed UnicodeData range")
			}
			first, start = start, -1
		} else if strings.HasSuffix(fields[1], ", Last>") {
			return fmt.Errorf("UnicodeData Last without First")
		}
		if len(fields[2]) != 2 {
			return fmt.Errorf("invalid general category %q", fields[2])
		}
		property := map[byte]string{'L': "letters", 'N': "numbers", 'P': "punctuationSymbols", 'S': "punctuationSymbols"}[fields[2][0]]
		if property != "" {
			for r := first; r <= cp; r++ {
				d.properties[property][r] = true
			}
		}
		if fields[13] != "" {
			mapped, err := sequence(fields[13])
			if err != nil || len(mapped) != 1 || first != cp {
				return fmt.Errorf("invalid simple lowercase mapping")
			}
			d.lower[cp] = mapped
		}
		if fields[12] != "" {
			mapped, err := sequence(fields[12])
			if err != nil || len(mapped) != 1 || first != cp {
				return fmt.Errorf("invalid simple uppercase mapping")
			}
			d.upper[cp] = mapped
		}
		return nil
	})
	if err == nil && start >= 0 {
		err = fmt.Errorf("unclosed UnicodeData final range")
	}
	return err
}

func (d *database) specialCasing(data []byte) error {
	if d.upper == nil {
		d.upper = map[rune][]rune{}
	}
	rules := 0
	err := lines(data, func(_ int, line string) error {
		body := strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		if body == "" {
			return nil
		}
		fields := strings.Split(body, ";")
		if len(fields) < 5 || len(fields) > 6 || len(fields) == 6 && strings.TrimSpace(fields[5]) != "" {
			return fmt.Errorf("unsupported SpecialCasing fields")
		}
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		cp, err := point(fields[0])
		if err != nil {
			return err
		}
		mapped, err := sequence(fields[1])
		if err != nil {
			return err
		}
		uppercase, err := sequence(fields[3])
		if err != nil {
			return err
		}
		condition := fields[4]
		if condition == "" {
			d.lower[cp] = mapped
			d.upper[cp] = uppercase
			return nil
		}
		for _, token := range strings.Fields(condition) {
			if token == "lt" || token == "tr" || token == "az" {
				return nil // Locale-specific rules do not belong to root casing.
			}
		}
		if condition != "Final_Sigma" || len(mapped) != 1 || mapped[0] > 0xffff || rules != 0 {
			return fmt.Errorf("unsupported root casing rule %q", condition)
		}
		if len(uppercase) != 1 || uppercase[0] != cp {
			return fmt.Errorf("unsupported root uppercase condition %q", condition)
		}
		d.finalSigma, d.finalLower, rules = cp, mapped[0], rules+1
		return nil
	})
	if err == nil && rules != 1 {
		err = fmt.Errorf("missing Final_Sigma root rule")
	}
	return err
}

func (d *database) ranges(data []byte, names map[string][]string) error {
	return lines(data, func(_ int, line string) error {
		body := strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		if body == "" {
			return nil
		}
		fields := strings.Split(body, ";")
		if len(fields) < 2 {
			return fmt.Errorf("invalid property record")
		}
		properties := names[strings.TrimSpace(fields[1])]
		if len(properties) == 0 {
			return nil
		}
		if len(fields) != 2 {
			return fmt.Errorf("unsupported property fields")
		}
		first, last, err := bounds(strings.TrimSpace(fields[0]))
		if err != nil {
			return err
		}
		for r := first; r <= last; r++ {
			for _, property := range properties {
				if d.properties[property][r] {
					return fmt.Errorf("overlapping property %s at %X", property, r)
				}
				d.properties[property][r] = true
			}
		}
		return nil
	})
}

func parseSources(inputs map[string][]byte, version string) (*database, error) {
	if !bytes.Contains(inputs["ReadMe.txt"], []byte("for Version "+version+" of the Unicode Standard")) {
		return nil, fmt.Errorf("UCD ReadMe version mismatch")
	}
	for _, name := range []string{"SpecialCasing", "DerivedCoreProperties", "Scripts"} {
		if !bytes.Contains(inputs[name+".txt"], []byte(name+"-"+version+".txt")) {
			return nil, fmt.Errorf("UCD version mismatch: %s", name)
		}
	}
	d := &database{lower: map[rune][]rune{}, upper: map[rune][]rune{}, properties: map[string][]bool{}}
	for _, name := range []string{"letters", "numbers", "cased", "ignorable", "cjkScripts", "unspacedScripts", "punctuationSymbols"} {
		d.properties[name] = make([]bool, codePointCount)
	}
	operations := []struct {
		name string
		read func([]byte) error
	}{
		{"UnicodeData.txt", d.unicodeData},
		{"SpecialCasing.txt", d.specialCasing},
		{"DerivedCoreProperties.txt", func(data []byte) error {
			return d.ranges(data, map[string][]string{"Cased": {"cased"}, "Case_Ignorable": {"ignorable"}})
		}},
		{"Scripts.txt", func(data []byte) error {
			return d.ranges(data, map[string][]string{
				"Han": {"cjkScripts", "unspacedScripts"}, "Hiragana": {"cjkScripts", "unspacedScripts"},
				"Katakana": {"cjkScripts", "unspacedScripts"}, "Hangul": {"cjkScripts"},
			})
		}},
	}
	for _, operation := range operations {
		if err := operation.read(inputs[operation.name]); err != nil {
			return nil, fmt.Errorf("%s: %w", operation.name, err)
		}
	}
	for cp, mapped := range d.lower {
		if len(mapped) == 1 && mapped[0] == cp {
			delete(d.lower, cp)
		}
	}
	for cp, mapped := range d.upper {
		if len(mapped) == 1 && mapped[0] == cp {
			delete(d.upper, cp)
		}
	}
	return d, nil
}
