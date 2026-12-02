package diagnostics

import (
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/ops/doctor"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/ops/preflight"
)

// NewPreflight supplies actual callable owners and canonical verification
// persistence. Unbound Doctor/security/architecture gates retain their errors.
func NewPreflight(doctorOwner doctor.Service, checks QualityChecks, environment []string) preflight.Service {
	checks.Environment = append([]string{}, environment...)
	return preflight.Service{Doctor: doctorOwner, Quality: preflight.QualityService{Checks: checks, Evidence: QualityEvidence{Environment: append([]string{}, environment...)}, Environment: append([]string{}, environment...)}, Release: preflight.ReleaseService{}}
}
