package depvuln

import (
	"context"
	"strings"
	"testing"

	"github.com/deepward-oss/deepward/pkg/sdk"
	"github.com/deepward-oss/deepward/pkg/sdk/deps"
	"github.com/deepward-oss/deepward/pkg/sdk/deps/depstest"
	"github.com/deepward-oss/deepward/pkg/sdk/sdktest"
)

const (
	jacksonYAML = "pkg:maven/com.fasterxml.jackson.dataformat/jackson-dataformat-yaml@2.15.0"
	jacksonPkg  = "pkg:maven/com.fasterxml.jackson.dataformat/jackson-dataformat-yaml"
)

// snakeAnalyzer scans root → jackson-dataformat-yaml 2.15.0 → snakeyaml at
// the given version; the advisory is fixed in fixedIn, and jackson's POM asks
// for snakeyaml 1.33 when listed is true.
func snakeAnalyzer(t *testing.T, snakeVersion, fixedIn string, listed bool) (*Analyzer, sdk.AnalyzeRequest) {
	t.Helper()
	snake := "pkg:maven/org.yaml/snakeyaml@" + snakeVersion
	g, err := deps.NewGraph(root, "test", []deps.Node{
		{ID: jacksonYAML, Ecosystem: deps.Maven, Name: "com.fasterxml.jackson.dataformat:jackson-dataformat-yaml", Version: "2.15.0", Scope: "compile"},
		{ID: snake, Ecosystem: deps.Maven, Name: "org.yaml:snakeyaml", Version: snakeVersion, Scope: "compile"},
	}, []deps.Edge{{From: root, To: jacksonYAML}, {From: jacksonYAML, To: snake}})
	if err != nil {
		t.Fatal(err)
	}
	declared := map[string]map[string]string{}
	if listed {
		declared[jacksonYAML] = map[string]string{"org.yaml:snakeyaml": "1.33"}
	}
	eco := &depstest.ListingEcosystem{
		Ecosystem: depstest.Ecosystem{FakeEcosystem: sdktest.FakeEcosystem{ID: "maven"},
			Registry: &depstest.FakeRegistry{Versions: map[string][]string{jacksonPkg: {"2.15.0"}}}},
		Deps: declared,
	}
	adv := deps.Advisory{ID: "CVE-SNAKE", DatabaseSeverity: "HIGH",
		Affected: []deps.Affected{{Ecosystem: deps.Maven, Name: "org.yaml:snakeyaml", Ranges: rng("0", fixedIn)}}}
	a := New()
	host := &sdktest.FakeHost{PluginsByKind: map[sdk.Kind][]sdk.Plugin{
		deps.KindAdvisorySource: {&depstest.FakeSource{ID: "osv", License: "CC-BY-4.0", Advisories: []deps.Advisory{adv}}},
		sdk.KindEcosystem:       {eco},
	}}
	if err := a.Init(context.Background(), host); err != nil {
		t.Fatal(err)
	}
	req := sdk.AnalyzeRequest{Project: &sdk.Project{ID: "maven:.", Ecosystem: "maven", Dir: ".", Manifests: []string{"pom.xml"}},
		Facts: factsOf{deps.FactDependencyGraph: g}}
	return a, req
}

func TestPinConflictsFixInNextMajor(t *testing.T) {
	a, req := snakeAnalyzer(t, "1.33", "2.0", true)
	f := byRule(sdktest.TestAnalyzer(t, a, req))["CVE-SNAKE"]
	conflicts, _ := f.Properties["pinConflicts"].([]map[string]any)
	if len(conflicts) != 1 || conflicts[0]["parent"] != "com.fasterxml.jackson.dataformat:jackson-dataformat-yaml" ||
		conflicts[0]["version"] != "2.15.0" || conflicts[0]["requested"] != "1.33" {
		t.Errorf("pinConflicts = %v", f.Properties["pinConflicts"])
	}
	rec := f.Properties["recommendation"].(string)
	if !strings.Contains(rec, "a pin to 2.0 would move org.yaml:snakeyaml to another major version under com.fasterxml.jackson.dataformat:jackson-dataformat-yaml 2.15.0 (asks for 1.33)") ||
		!strings.HasSuffix(rec, "prefer upgrading com.fasterxml.jackson.dataformat:jackson-dataformat-yaml instead of pinning") {
		t.Errorf("recommendation = %s", rec)
	}
	pin := f.Remediations[len(f.Remediations)-1]
	if !pin.Package.Pin || !pin.Last {
		t.Errorf("the conflicting pin must be tried last: %+v", pin)
	}
}

func TestPinConflictsSameMajor(t *testing.T) {
	a, _ := kafkaAnalyzer(t, []string{"4.4.0"}, map[string]map[string]string{kafkaPkg + "@4.4.0": {"at.yawk.lz4:lz4-java": "1.11.2"}})
	f := byRule(sdktest.TestAnalyzer(t, a, kafkaRequest(t)))["CVE-LZ4-1"]
	if _, ok := f.Properties["pinConflicts"]; ok {
		t.Errorf("pinConflicts = %v", f.Properties["pinConflicts"])
	}
	for _, r := range f.Remediations {
		if r.Last {
			t.Errorf("no remediation is moved last: %+v", r)
		}
	}
}

func TestPinConflictsExistingAndUnknown(t *testing.T) {
	// The parent asks for 1.33 but 2.0 is already resolved: pinning 2.2 does
	// not change the line.
	a, req := snakeAnalyzer(t, "2.0", "2.2", true)
	f := byRule(sdktest.TestAnalyzer(t, a, req))["CVE-SNAKE"]
	if _, ok := f.Properties["pinConflicts"]; ok {
		t.Errorf("existing conflict: %v", f.Properties["pinConflicts"])
	}
	// The parent's POM is unknown: the configured order is kept.
	a, req = snakeAnalyzer(t, "1.33", "2.0", false)
	f = byRule(sdktest.TestAnalyzer(t, a, req))["CVE-SNAKE"]
	if _, ok := f.Properties["pinConflicts"]; ok || f.Remediations[len(f.Remediations)-1].Last {
		t.Errorf("unknown request: %v %+v", f.Properties["pinConflicts"], f.Remediations)
	}
}

func TestConflictNoteWithoutAncestor(t *testing.T) {
	n := deps.Node{Name: "x:y"}
	note := conflictNote(n, deps.MustParseVersion(deps.Maven, "2.0"), probe{}, []pinConflict{{parent: deps.Node{Name: "a:b", Version: "1"}, requested: "1.0"}})
	if !strings.HasSuffix(note, "prefer upgrading the libraries that bring it instead of pinning") {
		t.Error(note)
	}
}
