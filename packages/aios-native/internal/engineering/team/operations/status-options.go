package operations

import (
	"math"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func StatusSkillOptions(v p.Value) p.Value {
	requested := 0.0
	if n := v.Get("requestedSkillCandidateLimit"); n.Kind == p.NumberKind && !math.IsNaN(n.Num) && !math.IsInf(n.Num, 0) {
		requested = math.Max(0, math.Floor(n.Num))
	}
	draft := text(v.Get("draftId"))
	export := v.Get("exportSkillCandidatePatchTemplate").Kind == p.BoolKind && v.Get("exportSkillCandidatePatchTemplate").Bool
	show := v.Get("showSkillCandidates").Kind == p.BoolKind && v.Get("showSkillCandidates").Bool || requested > 0 || export || draft != ""
	limit := 0.0
	view := "inline"
	if show {
		def := 6.0
		if v.Get("fastWatchMinimal").Truthy() {
			def = 3
		}
		limit = math.Min(20, requested)
		if limit == 0 {
			limit = def
		}
		limit = math.Max(1, limit)
		candidate := strings.ToLower(text(v.Get("skillCandidateView")))
		if candidate == "detail" || candidate == "list" {
			view = "detail"
		}
	}
	return fields(
		p.Field("showSkillCandidates", p.Bool(show)),
		p.Field("skillCandidateLimit", p.Num(limit)),
		p.Field("skillCandidateView", p.Str(view)),
		p.Field("exportSkillCandidatePatchTemplate", p.Bool(export && show)),
		p.Field("draftId", p.Str(draft)),
	)
}
