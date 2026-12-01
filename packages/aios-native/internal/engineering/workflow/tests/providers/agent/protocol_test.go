package agent_test

import (
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	vectors "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/providers"
	"testing"
)

func TestMain(m *testing.M)                              { fixture.Main(m) }
func TestAgentSourceVectorsThroughRealHost(t *testing.T) { vectors.Run(t, "agent") }
func TestAgentPreparationRequiresCanonicalPromotionProof(t *testing.T) {
	vectors.PreparationRequiresCanonicalPromotionProof(t)
}
