package engine

import (
	"context"
	"strings"
	"testing"

	"github.com/deepward-oss/deepward/pkg/sdk"
)

// majorOf returns the packages at major 3 or above, as conflicts.
func majorAtLeast3(v map[string]string) []string {
	var out []string
	for name, ver := range v {
		if ver >= "3.0" {
			out = append(out, name)
		}
	}
	return out
}

const guardCfg = "  guards: [conflicts]\n"

func TestGuardRejectsAndTriesNext(t *testing.T) {
	w := &graphWorld{alts: map[string][]sdk.Remediation{"p01": {bump("p01", "3.0"), bump("p01", "2.0")}}, conflicts: majorAtLeast3}
	summary, _, _, _ := runModes(t, w, map[string]string{"app": "p01=1.0\n"}, guardCfg)
	if !strings.Contains(summary, "item pkg:maven/g/p01 2.0 unverified=false") || strings.Contains(summary, "manual") {
		t.Errorf("the conflicting 3.0 is rejected, 2.0 is accepted:\n%s", summary)
	}
}

func TestGuardBaselineSuppressedAndOff(t *testing.T) {
	alts := map[string][]sdk.Remediation{"p01": {bump("p01", "3.0")}}
	// q is already in conflict before the fix: it rejects nothing.
	w := &graphWorld{alts: alts, conflicts: func(v map[string]string) []string {
		out := []string{"q"}
		if v["p01"] == "3.0" {
			out = append(out, "p01")
		}
		return out
	}}
	projects := map[string]string{"app": "p01=1.0\nq=3.0\n"}
	summary, _, _, _ := runModes(t, w, projects, guardCfg)
	if !strings.Contains(summary, "manual security/g:p01 major version conflict: p01 3.0 is resolved, but lib 1.0 asks for 1.x") {
		t.Errorf("a new conflict makes the target manual:\n%s", summary)
	}
	if strings.Contains(summary, "verification-failed") {
		t.Errorf("a guard rejection is not a verification failure:\n%s", summary)
	}
	accepted := "item pkg:maven/g/p01 3.0 unverified=false"
	suppressed, _, _, _ := runModes(t, w, projects, guardCfg+"ignore:\n  - id: conflict\n    purl: pkg:maven/g/p01\n    reason: works with 3.x\n")
	if !strings.Contains(suppressed, accepted) {
		t.Errorf("a suppressed conflict does not reject:\n%s", suppressed)
	}
	off, _, _, _ := runModes(t, w, projects, "  guards: []\n")
	if !strings.Contains(off, accepted) {
		t.Errorf("fix.guards: [] accepts:\n%s", off)
	}
}

func TestGuardManualSuggestion(t *testing.T) {
	w := &graphWorld{alts: map[string][]sdk.Remediation{"p01": {bump("p01", "3.0")}}, conflicts: majorAtLeast3}
	for _, mode := range []string{VerifyBatch, VerifyEach} {
		plan, err := w.engine(t, worldWorkspace(t, map[string]string{"app": "p01=1.0\n"}), "fix:\n  verify: "+mode+"\n"+guardCfg).PlanFixes(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(plan.Manual) != 1 || len(plan.Failed) != 0 || plan.Manual[0].Package != "pkg:maven/g/p01@1.0" ||
			!strings.Contains(plan.Manual[0].Suggestion, "ignore rule for conflict") {
			t.Errorf("%s: manual %+v failed %+v", mode, plan.Manual, plan.Failed)
		}
	}
}

func TestGuardInBatchWithoutExtraRebuild(t *testing.T) {
	content, names := packages(8, "1.0")
	w := &graphWorld{alts: map[string][]sdk.Remediation{}, conflicts: func(v map[string]string) []string {
		if v["p05"] == "2.0" {
			return []string{"p05"}
		}
		return nil
	}}
	for _, n := range names {
		w.alts[n] = []sdk.Remediation{bump(n, "2.0")}
	}
	summary, _, batch, each := runModes(t, w, map[string]string{"app": content}, guardCfg)
	if batch != 1 || each != 8 {
		t.Errorf("graph builds: batch %d (want 1), each %d (want 8)", batch, each)
	}
	if strings.Count(summary, "item ") != 7 || !strings.Contains(summary, "manual security/g:p05 major version conflict: p05 2.0") {
		t.Errorf("only p05 is rejected:\n%s", summary)
	}
}

func TestGuardBisectsUnattributedConflicts(t *testing.T) {
	content, names := packages(8, "1.0")
	// p03 at 2.0 makes a conflict on zz, which no change declares.
	w := &graphWorld{alts: map[string][]sdk.Remediation{}, conflicts: func(v map[string]string) []string {
		if v["p03"] == "2.0" {
			return []string{"zz"}
		}
		return nil
	}}
	for _, n := range names {
		w.alts[n] = []sdk.Remediation{bump(n, "2.0")}
	}
	summary, _, batch, _ := runModes(t, w, map[string]string{"app": content}, guardCfg)
	if batch < 2 {
		t.Errorf("graph builds: batch %d, bisection needs more than one", batch)
	}
	if strings.Count(summary, "item ") != 7 || !strings.Contains(summary, "manual security/g:p03 major version conflict: zz") {
		t.Errorf("bisection finds p03:\n%s", summary)
	}
}

func TestGuardNotEnabled(t *testing.T) {
	w := &graphWorld{alts: map[string][]sdk.Remediation{"p01": {bump("p01", "3.0")}}}
	plan, err := w.engine(t, worldWorkspace(t, map[string]string{"app": "p01=1.0\n"}), "fix:\n  guards: [conflicts]\n").PlanFixes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !hasWarning(plan.Result, "fix-guard-skipped") || len(plan.ChangeSets) != 1 {
		t.Errorf("warnings %+v, change sets %d", plan.Result.Warnings, len(plan.ChangeSets))
	}
	var c Config
	if err := decodeConfigForTest("fix:\n  guards: []\n", &c); err != nil || c.Fix.Guards == nil || len(c.Fix.GuardIDs()) != 0 {
		t.Errorf("empty guards: %v %+v", err, c.Fix.Guards)
	}
	c = Config{}
	if ids := c.Fix.GuardIDs(); len(ids) != 1 || ids[0] != "major-version-conflicts" {
		t.Errorf("default guards: %v", ids)
	}
	var none *fixGuards
	if none.newFindings(&sdk.ScanResult{}, sdk.Project{}, nil) != nil || len(none.analyzers(nil)) != 0 {
		t.Error("nil guards")
	}
	if v := guardVerdict([]sdk.Finding{{Rule: "r", Message: "a"}, {Message: "b"}}); v.why != "a (and 1 more)" || v.guard != "r" {
		t.Errorf("verdict: %+v", v)
	}
}
