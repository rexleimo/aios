package operations

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"math"
	"strings"
)

func StatusSkillOptions(v j.Value) j.Value {
	requested := 0.0
	if n := v.Get("requestedSkillCandidateLimit"); n.Kind == j.Number && !math.IsNaN(n.Num) && !math.IsInf(n.Num, 0) {
		requested = math.Max(0, math.Floor(n.Num))
	}
	draft := text(v.Get("draftId"))
	export := v.Get("exportSkillCandidatePatchTemplate").Kind == j.Boolean && v.Get("exportSkillCandidatePatchTemplate").Bool
	show := v.Get("showSkillCandidates").Kind == j.Boolean && v.Get("showSkillCandidates").Bool || requested > 0 || export || draft != ""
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
	return fields(j.Field("showSkillCandidates", j.Bool(show)), j.Field("skillCandidateLimit", j.Num(limit)), j.Field("skillCandidateView", j.Str(view)), j.Field("exportSkillCandidatePatchTemplate", j.Bool(export && show)), j.Field("draftId", j.Str(draft)))
}
