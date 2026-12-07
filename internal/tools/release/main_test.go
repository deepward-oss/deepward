package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const changelog = `# Changelog

## [Unreleased]

### Fixed

- Maven: a template POM made detection
  panic.

## [0.6.0] - 2026-12-07

### Added

- Decision requests.

[Unreleased]: https://github.com/o/r/compare/v0.6.0...HEAD
[0.6.0]: https://github.com/o/r/compare/v0.5.0...v0.6.0
`

func TestDecide(t *testing.T) {
	v0 := Version{0, 6, 0}
	v1 := Version{1, 2, 3}
	cases := []struct {
		v    Version
		s    Sections
		want Level
	}{
		{v0, Sections{}, None},
		{v0, Sections{"Fixed": {"a"}}, Patch},
		{v0, Sections{"Fixed": {"a"}, "Security": {"b"}}, Patch},
		{v0, Sections{"Fixed": {"a"}, "Added": {"b"}}, Minor},
		{v0, Sections{"Changed": {"**Breaking** x"}}, Minor},
		{v0, Sections{"Removed": {"x"}}, Minor},
		{v0, Sections{"Fixed": nil}, None},
		{v1, Sections{"Removed": {"x"}}, Major},
		{v1, Sections{"Changed": {"**Breaking** x"}, "Fixed": {"y"}}, Major},
		{v1, Sections{"Deprecated": {"x"}}, Minor},
		{v1, Sections{"Security": {"x"}}, Patch},
	}
	for _, c := range cases {
		if got := Decide(c.v, c.s); got != c.want {
			t.Errorf("Decide(%s, %v) = %s, want %s", c.v, c.s, got, c.want)
		}
	}
}

func TestBumpAndParse(t *testing.T) {
	v, err := ParseVersion("1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	if v.Bump(Major).String() != "2.0.0" || v.Bump(Minor).String() != "1.3.0" || v.Bump(Patch).String() != "1.2.4" {
		t.Error("bump")
	}
	for _, bad := range []string{"", "1.2", "v1.2.3", "1.2.3-rc.1"} {
		if _, err := ParseVersion(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestUnreleased(t *testing.T) {
	s, err := Unreleased(changelog)
	if err != nil {
		t.Fatal(err)
	}
	if len(s) != 1 || len(s["Fixed"]) != 1 || s["Fixed"][0] != "Maven: a template POM made detection panic." {
		t.Errorf("sections: %q", s)
	}
	empty, _ := Unreleased("## [Unreleased]\n\n## [0.1.0] - x\n\n### Added\n\n- y\n")
	if len(empty) != 0 {
		t.Errorf("empty: %q", empty)
	}
	if _, err := Unreleased("# Changelog\n"); err == nil {
		t.Error("missing section")
	}
}

func TestMoveUnreleased(t *testing.T) {
	got, err := MoveUnreleased(changelog, Version{0, 6, 0}, Version{0, 6, 1}, "2026-12-08")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"## [Unreleased]\n\n## [0.6.1] - 2026-12-08\n\n### Fixed\n",
		"[Unreleased]: https://github.com/o/r/compare/v0.6.1...HEAD\n[0.6.1]: https://github.com/o/r/compare/v0.6.0...v0.6.1\n[0.6.0]:",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if s, _ := Unreleased(got); len(s) != 0 {
		t.Errorf("Unreleased not emptied: %q", s)
	}
	if _, err := MoveUnreleased(got, Version{0, 6, 0}, Version{0, 6, 1}, "x"); err == nil {
		t.Error("duplicate section")
	}
	if _, err := MoveUnreleased("## [Unreleased]\n", Version{0, 6, 0}, Version{0, 6, 1}, "x"); err == nil {
		t.Error("missing link")
	}
	if _, err := MoveUnreleased("# none\n", Version{0, 6, 0}, Version{0, 6, 1}, "x"); err == nil {
		t.Error("missing section")
	}
}

func TestReplaceVersion(t *testing.T) {
	in := "ghcr.io/deepward-oss/deepward:0.6.0 scan\ngo install x/cmd/deepward@v0.6.0\n  v=0.6.0\n`deepward 0.6.0 (commit …, sdk 0.5.0)`\nlib 0.6.0 stays\n"
	want := "ghcr.io/deepward-oss/deepward:0.7.0 scan\ngo install x/cmd/deepward@v0.7.0\n  v=0.7.0\n`deepward 0.7.0 (commit …, sdk 0.5.0)`\nlib 0.6.0 stays\n"
	if got := ReplaceVersion(in, Version{0, 6, 0}, Version{0, 7, 0}); got != want {
		t.Errorf("got:\n%s", got)
	}
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	cl := filepath.Join(dir, "CHANGELOG.md")
	readme := filepath.Join(dir, "README.md")
	if err := os.WriteFile(cl, []byte(changelog), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(readme, []byte("deepward:0.6.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := run([]string{"-changelog", cl, "-from", "v0.6.0", "-files", readme, "-date", "2026-12-08"}, &out); code != 0 || out.String() != "version=0.6.1\nbump=patch\n" {
		t.Fatalf("dry run: %d %q", code, out.String())
	}
	if b, _ := os.ReadFile(cl); string(b) != changelog {
		t.Error("dry run wrote the changelog")
	}
	out.Reset()
	if code := run([]string{"-changelog", cl, "-from", "0.6.0", "-files", readme, "-bump", "minor", "-write"}, &out); code != 0 || out.String() != "version=0.7.0\nbump=minor\n" {
		t.Fatalf("write: %d %q", code, out.String())
	}
	if b, _ := os.ReadFile(readme); string(b) != "deepward:0.7.0\n" {
		t.Errorf("readme: %q", b)
	}
	out.Reset()
	if code := run([]string{"-changelog", cl, "-from", "0.7.0"}, &out); code != 0 || out.String() != "version=\nbump=none\n" {
		t.Errorf("nothing to release: %d %q", code, out.String())
	}
	for _, args := range [][]string{
		{"-changelog", cl, "-from", "x"},
		{"-changelog", filepath.Join(dir, "missing"), "-from", "0.7.0"},
		{"-changelog", cl, "-from", "0.7.0", "-bump", "huge"},
		{"-changelog", cl, "-from", "0.7.0", "-bump", "patch"},
	} {
		out.Reset()
		if code := run(args, &out); code != 1 {
			t.Errorf("%v: exit %d %q", args, code, out.String())
		}
	}
	if code := run([]string{"-nope"}, &out); code != 2 {
		t.Error("bad flag")
	}
}
