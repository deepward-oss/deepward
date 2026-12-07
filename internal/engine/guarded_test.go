package engine

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/deepward-oss/deepward/pkg/sdk"
	"github.com/deepward-oss/deepward/pkg/sdk/sdktest"
)

func TestGuardedConfig(t *testing.T) {
	var c Config
	if err := decodeConfigForTest("fix:\n  verify: each\n", &c); err != nil {
		t.Fatal(err)
	}
	if c.Fix.Guarded.Publish || c.Fix.GuardedLimit() != DefaultGuardedLimit || strings.Join(c.Fix.GuardedLabels(), ",") != "deepward-needs-decision" {
		t.Errorf("defaults: %+v", c.Fix.Guarded)
	}
	c = Config{}
	if err := decodeConfigForTest("fix:\n  guarded:\n    publish: true\n    labels: [decide]\n    limit: 0\n", &c); err != nil {
		t.Fatal(err)
	}
	if !c.Fix.Guarded.Publish || c.Fix.GuardedLimit() != 0 || strings.Join(c.Fix.GuardedLabels(), ",") != "decide" {
		t.Errorf("explicit: %+v", c.Fix.Guarded)
	}
	if err := decodeConfigForTest("fix:\n  guarded:\n    bogus: 1\n", &Config{}); err == nil || !strings.Contains(err.Error(), `unknown key "bogus"`) {
		t.Errorf("unknown key: %v", err)
	}
	limit := -1
	bad := Config{Fix: FixConfig{Guarded: GuardedConfig{Limit: &limit}}}
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "fix.guarded.limit") {
		t.Errorf("negative limit: %v", err)
	}
}

const guardedCfg = guardCfg + "  guarded:\n    publish: true\n"

func TestGuardedCandidateOnAndOff(t *testing.T) {
	w := &graphWorld{alts: map[string][]sdk.Remediation{"p01": {bump("p01", "3.0")}}, conflicts: majorAtLeast3}
	projects := map[string]string{"app": "p01=1.0\n"}
	off, _, _, _ := runModes(t, w, projects, guardCfg)
	if !strings.Contains(off, "manual security/g:p01 major version conflict: p01 3.0 is resolved, but lib 1.0 asks for 1.x decidable=true") ||
		strings.Contains(off, "item ") {
		t.Errorf("without fix.guarded.publish the target is manual and decidable:\n%s", off)
	}
	on, _, batchBuilds, eachBuilds := runModes(t, w, projects, guardedCfg)
	if !strings.Contains(on, "item pkg:maven/g/p01 3.0 unverified=false guarded=true") || strings.Contains(on, "manual") {
		t.Errorf("with fix.guarded.publish the pin is planned for a decision:\n%s", on)
	}
	if batchBuilds != 1 || eachBuilds != 1 {
		t.Errorf("no extra rebuild for the guarded candidate: batch %d, each %d", batchBuilds, eachBuilds)
	}
}

func TestGuardedNeedsClearedFindings(t *testing.T) {
	// 3.0 conflicts and is still vulnerable: not worth a decision.
	w := &graphWorld{alts: map[string][]sdk.Remediation{"p01": {bump("p01", "3.0")}}, conflicts: majorAtLeast3,
		vulnerable: func(name string, v map[string]string) bool { return v[name] != "" && v[name] < "4.0" }}
	summary, _, _, _ := runModes(t, w, map[string]string{"app": "p01=1.0\n"}, guardedCfg)
	if strings.Contains(summary, "item ") || !strings.Contains(summary, "decidable=false") {
		t.Errorf("a guarded change that leaves the advisory is not published:\n%s", summary)
	}
}

func TestUnverifiedWinsOverGuarded(t *testing.T) {
	w := &graphWorld{alts: map[string][]sdk.Remediation{"p01": {bump("p01", "3.0"), bump("p01", "2.5")}}, conflicts: majorAtLeast3,
		vulnerable: func(name string, v map[string]string) bool { return v[name] != "" && v[name] < "2.6" }}
	summary, _, _, _ := runModes(t, w, map[string]string{"app": "p01=1.0\n"}, guardedCfg+"  unverified:\n    publish: true\n")
	if !strings.Contains(summary, "item pkg:maven/g/p01 2.5 unverified=true guarded=false") {
		t.Errorf("the unverified 2.5 wins over the guarded 3.0:\n%s", summary)
	}
	guardedOnly, _, _, _ := runModes(t, w, map[string]string{"app": "p01=1.0\n"}, guardedCfg)
	if !strings.Contains(guardedOnly, "item pkg:maven/g/p01 3.0 unverified=false guarded=true") {
		t.Errorf("without fix.unverified.publish the guarded 3.0 is planned:\n%s", guardedOnly)
	}
}

func TestGuardedFoundByBisection(t *testing.T) {
	// p01 declares another package as affected, so its conflict matches no
	// unit and the batch is bisected.
	w := &graphWorld{alts: map[string][]sdk.Remediation{"p01": {bump("p01", "3.0", "pkg:maven/g/other")}, "p02": {bump("p02", "2.0")}},
		conflicts: majorAtLeast3}
	summary, _, _, _ := runModes(t, w, map[string]string{"app": "p01=1.0\np02=1.0\n"}, guardedCfg)
	if !strings.Contains(summary, "item pkg:maven/g/p01 3.0 unverified=false guarded=true") ||
		!strings.Contains(summary, "item pkg:maven/g/p02 2.0 unverified=false guarded=false") {
		t.Errorf("bisection isolates the guarded pin:\n%s", summary)
	}
}

func TestGuardedChangeStaysAppliedInItsGroup(t *testing.T) {
	w := &graphWorld{alts: map[string][]sdk.Remediation{"p01": {bump("p01", "3.0")}, "p02": {bump("p02", "2.0")}}, conflicts: majorAtLeast3}
	for _, mode := range []string{VerifyBatch, VerifyEach} {
		plan, err := w.engine(t, worldWorkspace(t, map[string]string{"app": "p01=1.0\np02=1.0\n"}),
			"fix:\n  verify: "+mode+"\n  grouping: project\n"+guardedCfg).PlanFixes(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(plan.ChangeSets) != 1 || len(plan.ChangeSets[0].Items) != 2 || !plan.ChangeSets[0].Guarded ||
			plan.ChangeSets[0].Items[1].Guarded || len(plan.Manual) != 0 {
			t.Errorf("%s: the p01 conflict must not reject p02 in the same group: %s", mode, planSummary(plan))
		}
	}
}

func TestGuardedChangeSets(t *testing.T) {
	w := &graphWorld{alts: map[string][]sdk.Remediation{"p01": {bump("p01", "3.0")}, "p02": {bump("p02", "2.0")}}, conflicts: majorAtLeast3,
		advice: func(_ context.Context, f sdk.Finding) ([]string, error) {
			return []string{"upgrade lib for " + f.Rule}, nil
		}}
	plan, err := w.engine(t, worldWorkspace(t, map[string]string{"app": "p01=1.0\np02=1.0\n"}), "fix:\n"+guardedCfg).PlanFixes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.ChangeSets) != 2 || plan.ChangeSets[0].Guarded || !plan.ChangeSets[1].Guarded {
		t.Fatalf("the decision request comes last: %s", planSummary(plan))
	}
	cs := plan.ChangeSets[1]
	if !contains(cs.Labels, "deepward-needs-decision") || contains(plan.ChangeSets[0].Labels, "deepward-needs-decision") {
		t.Errorf("labels: %v / %v", cs.Labels, plan.ChangeSets[0].Labels)
	}
	notes := cs.Items[0].Guards
	if len(notes) != 1 || notes[0].Analyzer != "conflicts" || notes[0].Rule != "conflict" || notes[0].Fingerprint == "" ||
		notes[0].Package != "pkg:maven/g/p01@3.0" || notes[0].Message != "p01 3.0 is resolved, but lib 1.0 asks for 1.x" ||
		len(notes[0].Advice) != 1 || notes[0].Advice[0] != "upgrade lib for conflict" {
		t.Errorf("guard notes: %+v", notes)
	}
	w.advice = func(context.Context, sdk.Finding) ([]string, error) { panic("boom") }
	plan, err = w.engine(t, worldWorkspace(t, map[string]string{"app": "p01=1.0\n"}), "fix:\n"+guardedCfg).PlanFixes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n := plan.ChangeSets[0].Items[0].Guards; len(n) != 1 || n[0].Advice != nil {
		t.Errorf("a failing advisor gives no advice: %+v", n)
	}
	found := false
	for _, wr := range plan.Result.Warnings {
		found = found || (wr.Code == "guard-advice-failed" && wr.Plugin == "conflicts" && strings.Contains(wr.Message, "boom"))
	}
	if !found {
		t.Errorf("warning expected: %+v", plan.Result.Warnings)
	}
}

func decisionSet(advice []string) ChangeSet {
	return ChangeSet{Project: sdk.Project{ID: "maven:.", Ecosystem: "maven", Dir: "."}, Group: "security/org.yaml:snakeyaml", Guarded: true,
		Items: []FixItem{{Package: "pkg:maven/org.yaml/snakeyaml", From: "1.33", To: "2.0", Pin: true, Guarded: true, Kind: sdk.KindVulnerability,
			Findings: []sdk.Finding{{Rule: "CVE-2022-1471", Kind: sdk.KindVulnerability, Severity: sdk.SeverityHigh}},
			Guards: []GuardNote{
				{Analyzer: "major-version-conflicts", Rule: "major-version-conflict", Title: "major version conflict", Fingerprint: "fp2",
					Message: "org.yaml:snakeyaml 2.0 is resolved, but jackson-dataformat-yaml 2.15.0 asks for 1.33", Package: "pkg:maven/org.yaml/snakeyaml@2.0",
					Properties: map[string]any{"requested": "1.33", "parent": map[string]any{"name": "jackson|yaml"}}, Advice: advice},
				{Rule: "other", Message: "m", Fingerprint: "fp1"},
			}}}}
}

func TestDecisionBody(t *testing.T) {
	body := Body(decisionSet([]string{"Upgrade `jackson`.", "Allow it:\n\n```yaml\nignore: []\n```"}))
	for _, want := range []string{
		"**Needs a decision.**",
		"### Why this needs a decision",
		"#### major version conflict\n\n> org.yaml:snakeyaml 2.0 is resolved, but jackson-dataformat-yaml 2.15.0 asks for 1.33",
		"| requested | `1.33` |",
		"| parent | `{\"name\":\"jackson\\|yaml\"}` |",
		"- Upgrade `jackson`.\n",
		"- Allow it:\n  \n  ```yaml\n  ignore: []\n  ```\n",
		"### Fixed vulnerabilities\n\n- CVE-2022-1471 (high)",
		"Close this request without merging to dismiss it",
		`"outcome":"decision","guards":["fp1","fp2"]`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "verified by **Deepward**") || strings.Contains(body, "Not verified") {
		t.Errorf("a decision request is neither verified nor unverified:\n%s", body)
	}
	generic := Body(decisionSet(nil))
	if !strings.Contains(generic, "```yaml\n  ignore:\n    - id: major-version-conflict\n      purl: pkg:maven/org.yaml/snakeyaml\n") ||
		!strings.Contains(generic, "  - id: other\n      reason:") {
		t.Errorf("generic advice:\n%s", generic)
	}
	mk, ok := ParseMarker(body)
	if !ok || mk.Outcome != OutcomeDecision || strings.Join(mk.Guards, ",") != "fp1,fp2" || mk.Group != "security/org.yaml:snakeyaml" {
		t.Errorf("marker: %+v", mk)
	}
	regular := decisionSet(nil)
	regular.Guarded = false
	if mk, _ := ParseMarker(Body(regular)); mk.Outcome != "" || mk.Guards != nil {
		t.Errorf("regular marker: %+v", mk)
	}
	old, ok := ParseMarker(`<!-- deepward:meta {"project":"maven:.","group":"g","items":["a@1"],"paused":true} -->`)
	if !ok || !old.Paused || old.Outcome != "" || old.Guards != nil {
		t.Errorf("old marker: %+v", old)
	}
}

// publishWorld plans p01 with either a verified 2.0 or a guarded 3.0 on the
// same branch, and publishes into one fake repository.
type publishWorld struct {
	t     *testing.T
	w     *graphWorld
	repo  *sdktest.FakeRepo
	extra bool // the guarded 3.0 also brings a conflict for q
}

func newPublishWorld(t *testing.T) *publishWorld {
	pw := &publishWorld{t: t, repo: sdktest.NewFakeRepo("main")}
	pw.w = &graphWorld{alts: map[string][]sdk.Remediation{}, conflicts: func(v map[string]string) []string {
		out := majorAtLeast3(v)
		if pw.extra && v["p01"] == "3.0" {
			out = append(out, "q")
		}
		return out
	}}
	return pw
}

func (pw *publishWorld) publish(to, cfg string, client sdk.PlatformClient) *PublishResult {
	pw.t.Helper()
	pw.w.alts["p01"] = []sdk.Remediation{bump("p01", to)}
	e := pw.w.engine(pw.t, worldWorkspace(pw.t, map[string]string{"app": "p01=1.0\n"}), "fix:\n"+guardedCfg+cfg)
	plan, err := e.PlanFixes(context.Background())
	if err != nil {
		pw.t.Fatal(err)
	}
	if client == nil {
		client = pw.repo
	}
	res, err := e.Publish(context.Background(), client, plan, "main")
	if err != nil {
		pw.t.Fatal(err)
	}
	return res
}

func (pw *publishWorld) last() sdk.ChangeRequest { return pw.repo.CRs[len(pw.repo.CRs)-1] }

func TestPublishDecisionLifecycle(t *testing.T) {
	pw := newPublishWorld(t)
	res := pw.publish("3.0", "", nil)
	if len(res.Created) != 1 || !res.Created[0].Draft || !contains(res.Created[0].Labels, "deepward-needs-decision") ||
		!strings.HasPrefix(res.Created[0].Title, "Deepward: [needs decision] ") || len(res.Warnings) != 0 {
		t.Fatalf("draft decision request: %+v", res)
	}
	// The conflict is gone: the same request turns into a ready, verified one.
	res = pw.publish("2.0", "", nil)
	cr := pw.last()
	if len(res.Updated) != 1 || cr.Draft || contains(cr.Labels, "deepward-needs-decision") || strings.Contains(cr.Title, "[needs decision]") ||
		len(pw.repo.CRs) != 1 {
		t.Errorf("ready: %+v %+v", res, cr)
	}
	// A guard now rejects the open regular request: it becomes a draft again.
	res = pw.publish("3.0", "", nil)
	if cr := pw.last(); len(res.Updated) != 1 || !cr.Draft || !strings.Contains(cr.Title, "[needs decision]") {
		t.Errorf("back to draft: %+v", cr)
	}
	// Commits by others pause it without touching its draft state.
	pw.repo.Commits[cr.SourceBranch] = append(pw.repo.Commits[cr.SourceBranch], sdk.CommitInfo{SHA: "h", AuthorName: "Dev"})
	res = pw.publish("2.0", "", nil)
	if cr := pw.last(); len(res.Paused) != 1 || !cr.Draft {
		t.Errorf("paused keeps the draft: %+v %+v", res, cr)
	}
}

func TestPublishDecisionWithoutDrafts(t *testing.T) {
	pw := newPublishWorld(t)
	pw.repo.NoDrafts = true
	res := pw.publish("3.0", "", nil)
	if len(res.Created) != 1 || res.Created[0].Draft || len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "did not create a draft") ||
		!strings.Contains(res.Created[0].Title, "[needs decision]") {
		t.Errorf("fallback to marker and labels: %+v", res)
	}
}

func TestPublishDecisionLimits(t *testing.T) {
	pw := newPublishWorld(t)
	res := pw.publish("3.0", "  guarded:\n    limit: 0\n", nil)
	if len(res.Created) != 0 || len(res.Deferred) != 1 {
		t.Errorf("decision limit reached, whatever the severity: %+v", res)
	}
	pw = newPublishWorld(t)
	res = pw.publish("3.0", "  limit: 0\n", nil)
	if len(res.Created) != 1 {
		t.Errorf("the bot limit does not apply to decisions: %+v", res)
	}
	// One open decision request does not count toward the bot limit.
	res = pw.publish("2.0", "  limit: 0\n  verify: each\n", nil)
	if len(res.Updated) != 1 {
		t.Errorf("update: %+v", res)
	}
}

func TestPublishDismissedDecision(t *testing.T) {
	pw := newPublishWorld(t)
	first := pw.publish("3.0", "", nil).Created[0]
	if err := pw.repo.CloseChangeRequest(context.Background(), first.ID); err != nil {
		t.Fatal(err)
	}
	res := pw.publish("3.0", "", nil)
	if len(res.Created) != 0 || len(res.Dismissed) != 1 || res.Dismissed[0].URL != first.URL {
		t.Fatalf("closed decision request is dismissed: %+v", res)
	}
	// A different set of conflicts creates a new request.
	pw.extra = true
	res = pw.publish("3.0", "", nil)
	if len(res.Created) != 1 || len(res.Dismissed) != 0 {
		t.Fatalf("changed conflict: %+v", res)
	}
	second := res.Created[0]
	// Merged requests dismiss nothing.
	_ = pw.repo.MergeChangeRequest(second.ID)
	if res := pw.publish("3.0", "", nil); len(res.Created) != 1 {
		t.Errorf("after a merge: %+v", res)
	}
	// A reopened request is updated as usual.
	pw.extra = false
	third := pw.last()
	_ = pw.repo.CloseChangeRequest(context.Background(), third.ID)
	_ = pw.repo.ReopenChangeRequest(first.ID)
	if res := pw.publish("3.0", "", nil); len(res.Updated) != 1 || res.Updated[0].ID != first.ID {
		t.Errorf("reopened: %+v", res)
	}
}

func TestPublishRegularClosedAndNoFinder(t *testing.T) {
	pw := newPublishWorld(t)
	regular := pw.publish("2.0", "", nil).Created[0]
	_ = pw.repo.CloseChangeRequest(context.Background(), regular.ID)
	if res := pw.publish("2.0", "", nil); len(res.Created) != 1 {
		t.Errorf("regular requests are not dismissed: %+v", res)
	}
	pw = newPublishWorld(t)
	first := pw.publish("3.0", "", nil).Created[0]
	_ = pw.repo.CloseChangeRequest(context.Background(), first.ID)
	res := pw.publish("3.0", "", struct{ sdk.PlatformClient }{pw.repo})
	if len(res.Created) != 1 || len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "cannot look up closed requests") {
		t.Errorf("without the finder: %+v", res)
	}
	// A closed regular request on the branch does not dismiss a decision.
	pw = newPublishWorld(t)
	regular = pw.publish("2.0", "", nil).Created[0]
	_ = pw.repo.CloseChangeRequest(context.Background(), regular.ID)
	if res := pw.publish("3.0", "", nil); len(res.Created) != 1 {
		t.Errorf("a closed regular request dismisses nothing: %+v", res)
	}
}

func TestDecisionJSON(t *testing.T) {
	pw := newPublishWorld(t)
	pw.w.alts["p01"] = []sdk.Remediation{bump("p01", "3.0")}
	plan, err := pw.w.engine(t, worldWorkspace(t, map[string]string{"app": "p01=1.0\n"}), "fix:\n"+guardedCfg).PlanFixes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(plan)
	for _, want := range []string{`"guarded":true`, `"guards":[{"analyzer":"conflicts","rule":"conflict"`, `"message":"p01 3.0 is resolved, but lib 1.0 asks for 1.x"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("plan JSON lacks %s:\n%s", want, data)
		}
	}
	first := pw.publish("3.0", "", nil).Created[0]
	_ = pw.repo.CloseChangeRequest(context.Background(), first.ID)
	data, _ = json.Marshal(pw.publish("3.0", "", nil))
	if !strings.Contains(string(data), `"dismissed":[{"changeSet":{`) || !strings.Contains(string(data), `"url":"`+first.URL+`"`) {
		t.Errorf("publish JSON:\n%s", data)
	}
}
