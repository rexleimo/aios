package distribution

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
)

func disjoint(a, b string) bool {
	a, ea := filepath.Abs(a)
	b, eb := filepath.Abs(b)
	if ea != nil || eb != nil {
		return false
	}
	relative, err := filepath.Rel(a, b)
	if err != nil {
		return true
	}
	return relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
func (s Service) Retire(ctx context.Context, install, retired string) error {
	if !disjoint(install, retired) || !disjoint(retired, install) {
		return fmt.Errorf("install and retired paths must be disjoint")
	}
	existing, err := s.Files.Inventory(ctx, retired)
	if err != nil {
		return err
	}
	if len(existing) != 0 {
		return fmt.Errorf("retired destination already exists")
	}
	if err = s.Files.Rename(ctx, install, retired); err != nil {
		return fmt.Errorf("retire installation (original retained; no holder signalled): %w", err)
	}
	return nil
}

// ReplacementError keeps recovery facts when an error-only outer adapter
// cannot return Outcome. Cause identity survives errors.Is/As and errors.Join.
type ReplacementError struct {
	Outcome Outcome
	Cause   error
}

func (e *ReplacementError) Error() string {
	return fmt.Sprintf("native update phase=%s recovery=%s: %v", e.Outcome.Phase, e.Outcome.Retired, e.Cause)
}
func (e *ReplacementError) Unwrap() error { return e.Cause }

func (s Service) Replace(ctx context.Context, request Replacement) (out Outcome, err error) {
	out = Outcome{Phase: "validate", Retired: request.Retired}
	defer func() {
		if err != nil && !out.RestoreComplete {
			err = &ReplacementError{Outcome: out, Cause: err}
		}
	}()
	if s.Files == nil || s.Artifacts == nil {
		return out, fmt.Errorf("replacement requires filesystem and authenticated artifact owner")
	}
	for _, pair := range [][2]string{{request.Install, request.Staged}, {request.Install, request.Retired}, {request.Staged, request.Retired}} {
		if !disjoint(pair[0], pair[1]) || !disjoint(pair[1], pair[0]) {
			return out, fmt.Errorf("replacement paths overlap")
		}
	}
	if _, err := s.Artifacts.Authenticate(ctx, request.Staged); err != nil {
		return out, fmt.Errorf("staged runtime authentication: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	out.Phase = "retire"
	if err := s.Retire(ctx, request.Install, request.Retired); err != nil {
		return out, err
	}
	out.Phase = "place"
	out.PartialNewTree = true
	if err := s.Files.Rename(ctx, request.Staged, request.Install); err != nil {
		if !errors.Is(err, syscall.EXDEV) {
			return out, fmt.Errorf("place new tree; recovery retained at %s: %w", request.Retired, err)
		}
		if err = s.Files.Copy(ctx, request.Staged, request.Install); err != nil {
			return out, fmt.Errorf("partial placement; recovery retained at %s: %w", request.Retired, err)
		}
	}
	out.Phase = "restore"
	if err := s.RestorePreserved(ctx, request.Retired, request.Install); err != nil {
		return out, err
	}
	out.RestoreComplete = true
	out.CleanupEligible = true
	out.proof = &cleanupProof{retired: request.Retired, install: request.Install}
	out.PartialNewTree = false
	// The source permits cleanup before post-install. A later failure does not
	// invent a whole-install rollback or remove restored user state.
	out = s.Finalize(ctx, out)
	out.Phase = "post-install"
	if s.Post != nil {
		if err := s.Post.Apply(ctx, request.Install); err != nil {
			return out, err
		}
	}
	out.Phase = "complete"
	return out, nil
}
func (s Service) Finalize(ctx context.Context, out Outcome) Outcome {
	if !out.RestoreComplete || !out.CleanupEligible || out.proof == nil || out.proof.retired != out.Retired {
		return out
	}
	if err := s.VerifyRestore(ctx, out.proof.retired, out.proof.install); err != nil {
		out.CleanupEligible = false
		out.CleanupWarning = "retired cleanup refused after restore changed: " + err.Error()
		return out
	}
	if err := s.Files.Remove(ctx, out.Retired); err != nil {
		out.CleanupWarning = fmt.Sprintf("retired cleanup failed; retained at %s: %s", out.Retired, err)
	}
	return out
}
