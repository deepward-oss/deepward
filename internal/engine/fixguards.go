package engine

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/deepward-oss/deepward/pkg/sdk"
)

// Verification guards (fix.guards): analyzers whose findings reject a
// change when the scan before the fix did not have them. The engine only
// compares fingerprints and package keys, so it does not need to know what
// a guard checks.

// fixGuards holds the guard analyzers of a fix run and the fingerprints of
// their findings in the scan before the fix, per project.
type fixGuards struct {
	ids      []string
	baseline map[string]map[string]bool
}

// newFixGuards drops the guards that are not enabled analyzers, with a
// warning, and collects the baseline from the scan before the fix.
func (e *Engine) newFixGuards(ctx context.Context, res *sdk.ScanResult) *fixGuards {
	g := &fixGuards{baseline: map[string]map[string]bool{}}
	for _, id := range e.cfg.Fix.GuardIDs() {
		p, ok := e.enabled[id]
		if !ok || p.Info().Kind != sdk.KindAnalyzer {
			msg := fmt.Sprintf("fix guard %s is skipped: it is not an enabled analyzer", id)
			e.log.WarnContext(ctx, msg)
			res.Warnings = append(res.Warnings, sdk.Warning{Code: "fix-guard-skipped", Message: msg})
			continue
		}
		if !contains(g.ids, id) {
			g.ids = append(g.ids, id)
		}
	}
	sort.Strings(g.ids)
	for _, f := range res.Findings {
		if !contains(g.ids, f.Analyzer) {
			continue
		}
		if g.baseline[f.Project] == nil {
			g.baseline[f.Project] = map[string]bool{}
		}
		g.baseline[f.Project][f.Fingerprint] = true
	}
	return g
}

// analyzers returns the analyzers a verification scan runs: those of the
// targeted findings and the guards.
func (g *fixGuards) analyzers(findings []sdk.Finding) []string {
	ids := analyzersOf(findings)
	if g == nil {
		return ids
	}
	for _, id := range g.ids {
		if !contains(ids, id) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// newFindings returns the guard findings of a project in a verification
// scan that are not suppressed, were not in the scan before the fix and are
// not allowed: allowed holds the fingerprints of guard findings that
// changes accepted for decision requests bring, which stay applied while
// other changes are verified.
func (g *fixGuards) newFindings(scan *sdk.ScanResult, p sdk.Project, allowed map[string]bool) []sdk.Finding {
	if g == nil {
		return nil
	}
	var out []sdk.Finding
	for _, f := range scan.Findings {
		if f.Project != p.ID || f.Suppression != nil || !contains(g.ids, f.Analyzer) || g.baseline[p.ID][f.Fingerprint] || allowed[f.Fingerprint] {
			continue
		}
		out = append(out, f)
	}
	return out
}

// guardVerdict rejects a change because of new guard findings: the reason
// is the first finding's title and message.
func guardVerdict(found []sdk.Finding) verdict {
	f := found[0]
	why := f.Message
	if f.Title != "" {
		why = f.Title + ": " + why
	}
	if len(found) > 1 {
		why += fmt.Sprintf(" (and %d more)", len(found)-1)
	}
	return verdict{why: why, guard: f.Rule, found: found}
}

// packageKeys returns the version-less, lower-case package URLs of a
// finding's package locations, as Remediation.Affects lists them.
func packageKeys(f sdk.Finding) []string {
	var out []string
	for _, l := range f.Locations {
		if l.Package == nil {
			continue
		}
		id := l.Package.PURL
		if i := strings.LastIndex(id, "@"); i > strings.LastIndex(id, "/") {
			id = id[:i]
		}
		out = append(out, strings.ToLower(id))
	}
	return out
}

// attribute matches new guard findings with the applied units whose
// declared affected packages include a package of the finding. It returns
// the findings of every matched unit and the findings no unit matches.
func attribute(found []sdk.Finding, applied []*unit) (map[*unit][]sdk.Finding, []sdk.Finding) {
	matched := map[*unit][]sdk.Finding{}
	var unmatched []sdk.Finding
	for _, f := range found {
		keys := packageKeys(f)
		hit := false
		for _, u := range applied {
			for _, a := range u.alt.Affects {
				if contains(keys, strings.ToLower(a)) {
					matched[u] = append(matched[u], f)
					hit = true
					break
				}
			}
		}
		if !hit {
			unmatched = append(unmatched, f)
		}
	}
	return matched, unmatched
}
