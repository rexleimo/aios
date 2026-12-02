package operations_test

import (
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func value(t *testing.T, raw string) p.Value {
	t.Helper()
	v, e := p.Parse([]byte(raw))
	if e != nil {
		t.Fatal(e)
	}
	return v
}

func TestWatchdogObservationNeverAuthorizesProcessActions(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{`{"paused":true,"blockedJobs":2,"rollbackArtifacts":1}`, "pause"},
		{`{"blockedJobs":2,"rollbackArtifacts":1}`, "rollback"},
		{`{"blockedJobs":1}`, "retry"},
		{`{"cpuState":"dead"}`, "respawn"},
		{`{"cpuState":"unknown"}`, "observe"},
		{`{"cpuState":"dead","commitAgeMinutes":null,"fileActivityAgeMinutes":null,"logAgeMinutes":null}`, "observe"},
	} {
		t.Run(tc.want+tc.raw, func(t *testing.T) {
			v := operations.WatchdogDecision(value(t, tc.raw))
			if v.Get("decision").Text != tc.want {
				t.Fatal(v)
			}
			if !v.Get("killPid").Nullish() {
				t.Fatal("weak observation gained signalling authority")
			}
		})
	}
}

func TestSkillOptionsRetainSourceCoercionsAndBounds(t *testing.T) {
	v := operations.StatusSkillOptions(value(t, `{"requestedSkillCandidateLimit":99,"skillCandidateView":"list"}`))
	if v.Get("skillCandidateLimit").Num != 20 || v.Get("skillCandidateView").Text != "detail" {
		t.Fatal(v)
	}
	v = operations.StatusSkillOptions(value(t, `{"requestedSkillCandidateLimit":"7"}`))
	if v.Get("showSkillCandidates").Bool || v.Get("skillCandidateLimit").Num != 0 {
		t.Fatal(v)
	}
	v = operations.StatusSkillOptions(value(t, `{"draftId":"  x  ","fastWatchMinimal":true}`))
	if v.Get("draftId").Text != "x" || v.Get("skillCandidateLimit").Num != 3 {
		t.Fatal(v)
	}
}
