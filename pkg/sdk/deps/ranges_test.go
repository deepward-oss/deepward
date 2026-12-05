package deps

import "testing"

func TestSameLine(t *testing.T) {
	cases := []struct {
		eco                 Ecosystem
		requested, resolved string
		same, known         bool
	}{
		{Maven, "1.33", "2.0", false, true},
		{Maven, "1.33", "1.34", true, true},
		{Maven, "[1.0,2.0)", "1.9", true, true},
		{Maven, "[1.0,2.0)", "2.0", false, true},
		{Maven, "[1.0,2.0),[3.0,4.0)", "3.1", true, true},
		{Maven, "(,1.0]", "2.0", false, true},
		{Maven, "[1.5]", "1.6", true, true},
		{Maven, "${jackson.version}", "2.0", false, false},
		{NuGet, "[9.0.1, )", "13.0.3", false, true},
		{NuGet, "9.0.1", "9.2.0", true, true},
		{NuGet, "[12.0.0, 14.0.0)", "13.0.3", true, true},
		{NPM, "^0.21.1", "0.27.2", false, true},
		{NPM, "^0.21.1", "0.21.4", true, true},
		{NPM, "^1.0.0 || ^2.0.0", "2.3.0", true, true},
		{NPM, "^1.0.0 || ^2.0.0", "3.0.0", false, true},
		{NPM, "^1.14.0", "1.16.3", true, true},
		{NPM, "^1.14.0", "2.0.0", false, true},
		{NPM, "^1.14.0", "2.0.0-beta.1", false, true},
		{NPM, "~1.2.3", "1.2.9", true, true},
		{NPM, ">=1.2.0 <3", "2.5.0", true, true},
		{NPM, ">= 1.2.0", "3.0.0", false, true},
		{NPM, "1.2.3 - 2.3", "2.3.9", true, true},
		{NPM, "1.x", "1.9.0", true, true},
		{NPM, "*", "7.0.0", true, true},
		{NPM, "", "1.0.0", false, false},
		{NPM, "<2.0.0", "3.0.0", false, true},
		{NPM, "npm:real-pkg@^4.1.0", "4.2.0", true, true},
		{NPM, "npm:^1.14.0", "1.15.0", true, true},
		{NPM, "latest", "1.0.0", false, false},
		{NPM, "git+https://example.com/x.git", "1.0.0", false, false},
		{NPM, "^0.0.3", "0.0.4", false, true},
		{CratesIO, "1.2", "1.9.0", true, true},
		{CratesIO, "0.4.1", "0.5.0", false, true},
		{CratesIO, ">=0.4, <0.6", "0.5.2", true, true},
		{Go, "v0.9.0", "v1.2.0", false, true},
		{Go, "v1.0.0", "v1.2.0", true, true},
		{Go, "v1.0.0", "not-a-version", false, false},
	}
	for _, c := range cases {
		same, known := SameLine(c.eco, c.requested, c.resolved)
		if same != c.same || known != c.known {
			t.Errorf("SameLine(%s, %q, %q) = %v, %v; want %v, %v", c.eco, c.requested, c.resolved, same, known, c.same, c.known)
		}
	}
}

func TestLines(t *testing.T) {
	cases := []struct {
		eco     Ecosystem
		version string
		line    string
	}{
		{Maven, "2.15.0", "2"}, {NuGet, "13.0.3", "13"}, {Go, "v0.9.0", "0"},
		{NPM, "2.3.0", "2"}, {NPM, "0.27.2", "0.27"}, {NPM, "0.0.3", "0.0.3"}, {CratesIO, "0.4.1", "0.4"},
	}
	for _, c := range cases {
		if got, ok := Line(c.eco, c.version); !ok || got != c.line {
			t.Errorf("Line(%s, %q) = %q, %v", c.eco, c.version, got, ok)
		}
	}
	if _, ok := Line(Maven, "RELEASE"); ok {
		t.Error("Line(RELEASE) should not be known")
	}
	req := []struct {
		eco       Ecosystem
		requested string
		line      string
		ok        bool
	}{
		{Maven, "1.33", "1", true}, {NuGet, "[9.0.1, )", "9", true}, {NPM, "^0.21.1", "0.21", true},
		{NPM, "^2.0.0 || ^1.0.0", "1", true}, {NPM, "*", "", false}, {Maven, "(,1.0]", "", false}, {Go, "bad", "", false},
	}
	for _, c := range req {
		if got, ok := RequestedLine(c.eco, c.requested); ok != c.ok || got != c.line {
			t.Errorf("RequestedLine(%s, %q) = %q, %v", c.eco, c.requested, got, ok)
		}
	}
}

func TestParseRequirementErrors(t *testing.T) {
	for _, c := range []struct {
		eco Ecosystem
		s   string
	}{
		{Maven, "[1.0,2.0"}, {Maven, "[]"}, {Maven, "[1.0] x"},
		{CratesIO, "1.0,,2"}, {NPM, ">=a.b"}, {Ecosystem("Pub"), "1.0"},
	} {
		if _, err := ParseRequirement(c.eco, c.s); err == nil {
			t.Errorf("ParseRequirement(%s, %q) should fail", c.eco, c.s)
		}
	}
	for _, s := range []string{"^1.2.3", "~1.2", "=1.0.0", "1.2.3", "v1.2.3"} {
		if _, _, ok := SimpleNPMRange(s); !ok {
			t.Errorf("SimpleNPMRange(%q) should match", s)
		}
	}
	if _, _, ok := SimpleNPMRange(">=1 <2"); ok {
		t.Error("SimpleNPMRange should reject compound ranges")
	}
}

func TestRequirementHighest(t *testing.T) {
	r, err := ParseRequirement(NPM, "^1.14.0")
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := r.Highest([]string{"1.13.0", "1.14.0", "1.15.6", "1.16.0-beta.1", "2.0.0", "junk"}); !ok || got != "1.15.6" {
		t.Errorf("highest = %q %v", got, ok)
	}
	if _, ok := r.Highest([]string{"2.0.0"}); ok {
		t.Error("nothing satisfies the range")
	}
	if v, _ := ParseVersion(NPM, "1.20.0"); !r.Contains(v) {
		t.Error("contains")
	}
}
