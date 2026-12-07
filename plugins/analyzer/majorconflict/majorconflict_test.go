package majorconflict

import (
	"context"
	"strings"
	"testing"

	"github.com/deepward-oss/deepward/pkg/sdk"
	"github.com/deepward-oss/deepward/pkg/sdk/deps"
	"github.com/deepward-oss/deepward/pkg/sdk/deps/depstest"
	"github.com/deepward-oss/deepward/pkg/sdk/sdktest"
)

const root = "project:maven:."

type facts map[string]any

func (f facts) Fact(_ context.Context, name string) (any, error) {
	if v, ok := f[name]; ok {
		return v, nil
	}
	return nil, &sdk.FactError{Name: name}
}

const (
	api      = "module:api/pom.xml"
	jackson  = "pkg:maven/com.fasterxml.jackson.dataformat/jackson-dataformat-yaml@2.15.0"
	internal = "pkg:maven/com.acme/internal-lib@1.0"
	guava33  = "pkg:maven/com.google.guava/guava@33.0.0-jre"
	lib      = "pkg:maven/org.example/lib@1.2"
	io       = "pkg:maven/commons-io/commons-io@2.16.1"
)

func maven(id, name, version string) deps.Node {
	return deps.Node{ID: id, Ecosystem: deps.Maven, Name: name, Version: version, Scope: deps.ScopeCompile}
}

// mavenGraph: the api module declares jackson, internal-lib, guava and lib;
// jackson asks for snakeyaml 1.33 (POM), internal-lib's POM is unknown, lib
// asks for guava 31.1-jre and commons-io 2.11.0.
func mavenGraph(t *testing.T, snakeVersion string) *deps.Graph {
	t.Helper()
	snake := "pkg:maven/org.yaml/snakeyaml@" + snakeVersion
	nodes := []deps.Node{
		{ID: api, Kind: deps.KindModule, Name: "api", Ecosystem: deps.Maven, Attributes: map[string]string{"manifest": "api/pom.xml"}},
		maven(jackson, "com.fasterxml.jackson.dataformat:jackson-dataformat-yaml", "2.15.0"),
		maven(snake, "org.yaml:snakeyaml", snakeVersion),
		maven(internal, "com.acme:internal-lib", "1.0"),
		maven(guava33, "com.google.guava:guava", "33.0.0-jre"),
		maven(lib, "org.example:lib", "1.2"),
		maven(io, "commons-io:commons-io", "2.16.1"),
	}
	edges := []deps.Edge{
		{From: root, To: api},
		{From: api, To: jackson}, {From: api, To: internal}, {From: api, To: guava33, Requested: "33.0.0-jre"}, {From: api, To: lib},
		{From: api, To: snake, Requested: snakeVersion},
		{From: jackson, To: snake},
		{From: internal, To: io},
		{From: lib, To: guava33}, {From: lib, To: io},
	}
	g, err := deps.NewGraph(root, "t", nodes, edges)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func setup(t *testing.T, g *deps.Graph, eco sdk.Plugin) (*Analyzer, sdk.AnalyzeRequest) {
	t.Helper()
	a := New()
	host := &sdktest.FakeHost{}
	if eco != nil {
		host.PluginsByKind = map[sdk.Kind][]sdk.Plugin{sdk.KindEcosystem: {eco}}
	}
	if err := a.Init(context.Background(), host); err != nil {
		t.Fatal(err)
	}
	req := sdk.AnalyzeRequest{Project: &sdk.Project{ID: "maven:.", Ecosystem: "maven", Dir: ".", Manifests: []string{"pom.xml"}},
		Facts: facts{deps.FactDependencyGraph: g}}
	return a, req
}

func listing() *depstest.ListingEcosystem {
	return &depstest.ListingEcosystem{
		Ecosystem: depstest.Ecosystem{FakeEcosystem: sdktest.FakeEcosystem{ID: "maven"}},
		Deps: map[string]map[string]string{
			"pkg:maven/com.fasterxml.jackson.dataformat/jackson-dataformat-yaml@2.15.0": {"org.yaml:snakeyaml": "1.33"},
			"pkg:maven/org.example/lib@1.2":                                             {"com.google.guava:guava": "31.1-jre", "commons-io:commons-io": "2.11.0"},
		},
	}
}

func TestMavenConflicts(t *testing.T) {
	a, req := setup(t, mavenGraph(t, "2.0"), listing())
	got, err := a.Analyze(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("findings = %+v", got)
	}
	byPkg := map[string]sdk.Finding{}
	for _, f := range got {
		if err := f.Validate(); err != nil {
			t.Error(err)
		}
		byPkg[f.Locations[0].Package.PURL] = f
	}
	snake := byPkg["pkg:maven/org.yaml/snakeyaml@2.0"]
	if snake.Message != "org.yaml:snakeyaml 2.0 is resolved, but com.fasterxml.jackson.dataformat:jackson-dataformat-yaml 2.15.0 asks for 1.33" ||
		snake.Kind != sdk.KindCompatibility || snake.Rule != Rule || snake.Severity != sdk.SeverityLow || len(snake.Remediations) != 0 {
		t.Errorf("snakeyaml finding = %+v", snake)
	}
	if snake.Properties["requested"] != "1.33" || snake.Properties["resolved"] != "2.0" || snake.Properties["source"] != "published metadata" ||
		snake.Properties["parent"].(map[string]any)["name"] != "com.fasterxml.jackson.dataformat:jackson-dataformat-yaml" {
		t.Errorf("snakeyaml properties = %v", snake.Properties)
	}
	loc := snake.Locations[0].Package
	if len(loc.Paths) == 0 || loc.Paths[0][0] != api || !loc.Direct || len(loc.Modules) != 1 {
		t.Errorf("snakeyaml location = %+v", loc)
	}
	// The module declares guava 33 itself: only the library is reported.
	guava := byPkg[guava33]
	if !strings.Contains(guava.Message, "org.example:lib 1.2 asks for 31.1-jre") {
		t.Errorf("guava finding = %+v", guava)
	}
	// commons-io 2.11.0 → 2.16.1 is the same line; internal-lib's POM is
	// unknown: one warning for the project.
	if _, ok := byPkg[io]; ok {
		t.Error("same line must not be reported")
	}
	w := a.Warnings()
	if len(w) != 1 || w[0].Code != "requested-version-unknown" || w[0].Project != "maven:." || !strings.Contains(w[0].Message, "1 dependency edges") ||
		!strings.Contains(w[0].Message, "com.acme:internal-lib 1.0") {
		t.Errorf("warnings = %+v", w)
	}
}

func TestFingerprintKeepsLines(t *testing.T) {
	fp := func(version string) string {
		a, req := setup(t, mavenGraph(t, version), listing())
		got, err := a.Analyze(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range got {
			if strings.Contains(f.Message, "snakeyaml") {
				return f.Fingerprint
			}
		}
		t.Fatalf("no snakeyaml finding for %s", version)
		return ""
	}
	a, b, c := fp("2.0"), fp("2.2"), fp("3.0")
	if a == "" || a != b {
		t.Errorf("2.0 → 2.2 changed the fingerprint: %s vs %s", a, b)
	}
	if a == c {
		t.Error("another resolved line must change the fingerprint")
	}
}

func TestEdgeRequestedVersions(t *testing.T) {
	const (
		app      = "project:npm:."
		axios    = "pkg:npm/axios@0.21.4"
		follow   = "pkg:npm/follow-redirects@2.0.0"
		legacy   = "pkg:npm/legacy@1.0.0"
		multi    = "pkg:npm/multi@1.0.0"
		cratesID = "pkg:cargo/serde@1.0.0"
	)
	nodes := []deps.Node{
		{ID: axios, Ecosystem: deps.NPM, Name: "axios", Version: "0.21.4"},
		{ID: follow, Ecosystem: deps.NPM, Name: "follow-redirects", Version: "2.0.0"},
		{ID: legacy, Ecosystem: deps.NPM, Name: "legacy", Version: "1.0.0"},
		{ID: multi, Ecosystem: deps.NPM, Name: "multi", Version: "1.0.0"},
		{ID: cratesID, Ecosystem: deps.CratesIO, Name: "serde", Version: "1.0.0"},
	}
	edges := []deps.Edge{
		{From: app, To: axios}, {From: app, To: legacy}, {From: app, To: multi}, {From: app, To: cratesID},
		{From: axios, To: follow, Requested: "^1.14.0"},
		{From: multi, To: follow, Requested: "^1.0.0 || ^2.0.0"},
		{From: legacy, To: follow, Requested: "git+https://example.com/f.git"},
	}
	g, err := deps.NewGraph(app, "t", nodes, edges)
	if err != nil {
		t.Fatal(err)
	}
	reg := &depstest.ListingEcosystem{Ecosystem: depstest.Ecosystem{FakeEcosystem: sdktest.FakeEcosystem{ID: "npm"}}}
	a, req := setup(t, g, reg)
	req.Project = &sdk.Project{ID: "npm:.", Ecosystem: "npm", Dir: "."}
	got, err := a.Analyze(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Message != "follow-redirects 2.0.0 is resolved, but axios 0.21.4 asks for ^1.14.0" ||
		got[0].Properties["source"] != "dependency graph" || got[0].Properties["requestedLine"] != "1" {
		t.Errorf("findings = %+v", got)
	}
	if reg.Calls.Load() != 0 {
		t.Errorf("the registry was queried %d times", reg.Calls.Load())
	}
	if len(a.Warnings()) != 0 {
		t.Errorf("an unparsable range is skipped silently: %+v", a.Warnings())
	}
}

func TestNoRegistryAndErrors(t *testing.T) {
	a, req := setup(t, mavenGraph(t, "2.0"), nil)
	got, err := a.Analyze(context.Background(), req)
	if err != nil || len(got) != 0 {
		t.Fatalf("without a registry: %v %v", got, err)
	}
	if w := a.Warnings(); len(w) != 1 || !strings.Contains(w[0].Message, "cannot list") {
		t.Errorf("warnings = %+v", w)
	}
	if got, err := a.Analyze(context.Background(), sdk.AnalyzeRequest{}); got != nil || err != nil {
		t.Error("workspace scope")
	}
	req.Facts = facts{}
	if _, err := a.Analyze(context.Background(), req); err == nil {
		t.Error("missing graph")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, req = setup(t, mavenGraph(t, "2.0"), listing())
	if _, err := a.Analyze(ctx, req); err == nil {
		t.Error("cancelled")
	}
	if a.Info().ID != ID || a.Scope() != sdk.ScopeProject || a.Requires()[0] != deps.FactDependencyGraph {
		t.Error("metadata")
	}
	if New().registry("maven") != nil {
		t.Error("no host")
	}
}

func TestWarningsPerRun(t *testing.T) {
	a, req := setup(t, mavenGraph(t, "2.0"), listing())
	for range 2 {
		if _, err := a.Analyze(context.Background(), req); err != nil {
			t.Fatal(err)
		}
	}
	if w := a.Warnings(); len(w) != 1 {
		t.Fatalf("a project analyzed twice keeps one warning: %+v", w)
	}
	if err := a.Init(context.Background(), &sdktest.FakeHost{}); err != nil {
		t.Fatal(err)
	}
	if w := a.Warnings(); len(w) != 0 {
		t.Errorf("Init must clear the warnings of an earlier run: %+v", w)
	}
}

func TestAdviceForMavenConflict(t *testing.T) {
	a, req := setup(t, mavenGraph(t, "2.0"), listing())
	got, err := a.Analyze(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	var snake sdk.Finding
	for _, f := range got {
		if strings.HasPrefix(f.Locations[0].Package.PURL, "pkg:maven/org.yaml/snakeyaml") {
			snake = f
		}
	}
	advice, err := a.Advise(context.Background(), snake)
	if err != nil || len(advice) != 2 {
		t.Fatalf("advice = %q %v", advice, err)
	}
	if advice[0] != "Upgrade `com.fasterxml.jackson.dataformat:jackson-dataformat-yaml` (now 2.15.0) to a release that asks for `org.yaml:snakeyaml` 2.x, then run `deepward fix` again." {
		t.Errorf("upgrade advice = %q", advice[0])
	}
	for _, want := range []string{"```yaml\nignore:\n  - id: major-version-conflict\n    purl: pkg:maven/org.yaml/snakeyaml\n",
		"reason: com.fasterxml.jackson.dataformat:jackson-dataformat-yaml 2.15.0 works with org.yaml:snakeyaml 2.x"} {
		if !strings.Contains(advice[1], want) {
			t.Errorf("ignore advice lacks %q:\n%s", want, advice[1])
		}
	}
}

func TestAdviceForNPMCaretLine(t *testing.T) {
	f := sdk.Finding{Rule: Rule, Locations: []sdk.Location{{Package: &sdk.PackageLocation{PURL: "pkg:npm/axios@0.27.2"}}},
		Properties: map[string]any{
			"package":      map[string]any{"name": "axios", "version": "0.27.2"},
			"parent":       map[string]any{"name": "client", "version": "1.0.0"},
			"resolvedLine": "0.27",
		}}
	advice, err := New().Advise(context.Background(), f)
	if err != nil || len(advice) != 2 || !strings.Contains(advice[0], "`axios` 0.27.x") || !strings.Contains(advice[1], "purl: pkg:npm/axios\n") {
		t.Errorf("advice = %q %v", advice, err)
	}
	if advice, _ := New().Advise(context.Background(), sdk.Finding{Rule: "other"}); advice != nil {
		t.Error("other rules get no advice")
	}
	if advice, _ := New().Advise(context.Background(), sdk.Finding{Rule: Rule}); advice != nil {
		t.Error("no properties, no advice")
	}
}
