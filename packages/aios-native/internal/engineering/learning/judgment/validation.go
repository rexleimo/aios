package judgment

import (
	"fmt"
	"strings"

	c "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/compatibility"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func ValidateQuestions(questions Value) (Value, []string) {
	if questions.Kind != p.ObjectKind {
		return c.V(nil), []string{"questions must be an object"}
	}
	if len(questions.Keys()) == 0 {
		return c.V(nil), []string{"questions must contain at least one question"}
	}
	out := c.O()
	errors := []string{}
	for _, id := range questions.Keys() {
		q := questions.Get(id)
		prefix := fmt.Sprintf("question %q", id)
		if q.Kind != p.ObjectKind {
			errors = append(errors, prefix+" must be an object")
			continue
		}
		typ := q.Get("type")
		if typ.Kind != p.StringKind || !c.Contains([]string{"noul", "choice", "score"}, typ.Text) {
			errors = append(errors, fmt.Sprintf("%s has unsupported type \"%s\" (expected one of noul, choice, score)", prefix, typ.String()))
			continue
		}
		instructions := q.Get("instructions")
		if !nonempty(instructions) && !(instructions.Kind == p.ArrayKind && len(instructions.Items) > 0) && !(instructions.Kind == p.ObjectKind && len(instructions.Keys()) > 0) {
			errors = append(errors, prefix+" requires non-empty instructions")
			continue
		}
		criteria := q.Get("criteria")
		next := c.O("type", typ, "instructions", instructions)
		switch typ.Text {
		case "noul":
			if criteria.Kind != p.Missing {
				if criteria.Kind != p.ObjectKind {
					errors = append(errors, prefix+" (noul) criteria must be an object with true/false descriptions")
					continue
				}
				extra := []string{}
				valid := true
				for _, k := range criteria.Keys() {
					if k != "true" && k != "false" {
						extra = append(extra, k)
					}
					if !nonempty(criteria.Get(k)) {
						valid = false
					}
				}
				if len(extra) > 0 {
					errors = append(errors, prefix+" (noul) criteria only accepts true/false (got "+strings.Join(extra, ", ")+")")
					continue
				}
				if !valid {
					errors = append(errors, prefix+" (noul) criteria values must be non-empty strings")
					continue
				}
				next.Set("criteria", c.Spread(criteria))
			}
		case "choice":
			if criteria.Kind != p.ObjectKind || len(criteria.Keys()) < 2 {
				errors = append(errors, prefix+" (choice) requires a criteria map with at least two options")
				continue
			}
			bad := ""
			for _, k := range criteria.Keys() {
				v := criteria.Get(k)
				if v.Kind != p.NullKind && !nonempty(v) {
					bad = fmt.Sprintf("%s (choice) criteria[\"%s\"] must be a string or null", prefix, k)
					break
				}
			}
			if bad != "" {
				errors = append(errors, bad)
				continue
			}
			next.Set("criteria", c.Spread(criteria))
		case "score":
			valid := criteria.Kind == p.ArrayKind && len(criteria.Items) >= 2
			for _, v := range criteria.Items {
				if !nonempty(v) {
					valid = false
				}
			}
			if !valid {
				errors = append(errors, prefix+" (score) requires an ordered criteria array with at least two level descriptions")
				continue
			}
			next.Set("criteria", p.Arr(criteria.Items...))
		}
		out.Set(id, next)
	}
	if len(errors) > 0 {
		return c.V(nil), errors
	}
	return out, errors
}

func ValidateAnswer(id string, q, a Value) (Value, []string) {
	prefix := fmt.Sprintf("answer %q", id)
	if a.Kind != p.ObjectKind {
		return c.V(nil), []string{prefix + " is not an object"}
	}
	typ := q.Get("type").String()
	if a.Get("type").Kind != q.Get("type").Kind || a.Get("type").String() != typ {
		return c.V(nil), []string{prefix + " type mismatch: sent " + typ + ", got " + a.Get("type").String()}
	}
	errors := []string{}
	if typ == "noul" {
		if !c.Unit(a.Get("noul")) {
			return c.V(nil), []string{prefix + " (noul) requires noul in [0, 1]"}
		}
		return c.O("type", "noul", "noul", a.Get("noul"), "confidence", nil), errors
	}
	if typ == "choice" {
		choice := a.Get("choice")
		if !nonempty(choice) || !c.Contains(q.Get("criteria").Keys(), choice.Text) {
			errors = append(errors, prefix+" (choice) returned \""+choice.String()+"\" which is not one of the declared options")
		}
	} else if !c.Finite(a.Get("score")) {
		errors = append(errors, prefix+" (score) requires a finite score")
	}
	if !c.Unit(a.Get("confidence")) {
		errors = append(errors, prefix+" ("+typ+") requires confidence in [0, 1]")
	}
	probs := a.Get("probabilities")
	if probs.Kind != p.ObjectKind {
		errors = append(errors, prefix+" ("+typ+") requires a probabilities map")
	} else {
		invalid := false
		for _, k := range probs.Keys() {
			if !c.Finite(probs.Get(k)) || (typ == "choice" && !c.Contains(q.Get("criteria").Keys(), k)) {
				invalid = true
			}
		}
		if invalid {
			desc := "level keys"
			if typ == "choice" {
				desc = "declared options"
			}
			errors = append(errors, prefix+" ("+typ+") probabilities must map "+desc+" to finite numbers")
		}
	}
	if len(errors) > 0 {
		return c.V(nil), errors
	}
	key := "score"
	if typ == "choice" {
		key = "choice"
	}
	out := c.O("type", typ, key, a.Get(key), "confidence", a.Get("confidence"), "probabilities", c.Spread(probs))
	if typ == "score" {
		legend := c.V(nil)
		if a.Get("legend").Kind == p.ObjectKind {
			legend = c.Spread(a.Get("legend"))
		}
		out.Set("legend", legend)
	}
	return out, errors
}
