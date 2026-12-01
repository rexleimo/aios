package skill_test

import (
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	vectors "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/providers"
	"testing"
)

func TestMain(m *testing.M)                              { fixture.Main(m) }
func TestSkillSourceVectorsThroughRealHost(t *testing.T) { vectors.Run(t, "skill") }
