package distribution

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var versionPattern = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)`)

func Compare(current, candidate string) string {
	a, b := versionPattern.FindStringSubmatch(strings.TrimSpace(current)), versionPattern.FindStringSubmatch(strings.TrimSpace(candidate))
	if a == nil || b == nil {
		return "invalid"
	}
	for i := 1; i <= 3; i++ {
		x, _ := strconv.ParseFloat(a[i], 64)
		y, _ := strconv.ParseFloat(b[i], 64)
		if y > x {
			return "newer"
		}
		if y < x {
			return "older"
		}
	}
	return "equal"
}

type UpdatePlan struct {
	Current   string  `json:"current"`
	Release   Release `json:"release"`
	Available bool    `json:"available"`
	Reason    string  `json:"reason"`
	DryRun    bool    `json:"dryRun"`
}

func CheckUpdate(ctx context.Context, source Releases, repo, current string) (UpdatePlan, error) {
	out := UpdatePlan{Current: current}
	if source == nil {
		return out, fmt.Errorf("release read transport unavailable")
	}
	releases, err := source.List(ctx, repo)
	if err != nil {
		return out, err
	}
	for _, r := range releases {
		if r.Draft || r.Prerelease {
			continue
		}
		if r.Version == "" {
			r.Version = strings.TrimPrefix(r.Tag, "v")
		}
		if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(r.Version) {
			continue
		}
		if out.Release.Version == "" || Compare(out.Release.Version, r.Version) == "newer" {
			out.Release = r
		}
	}
	if out.Release.Version == "" {
		return out, fmt.Errorf("no stable release found")
	}
	out.Available = Compare(current, out.Release.Version) == "newer"
	if !out.Available {
		out.Reason = "not-newer-than-installed"
	}
	return out, nil
}
