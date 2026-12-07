// Command release prepares a release from the "Unreleased" section of
// CHANGELOG.md: it picks the next version from the kinds of changes listed
// there (see docs/versioning.md), moves the entries to a new version section,
// updates the changelog links and the version shown in the docs.
//
//	go run ./internal/tools/release -from 0.6.0            # dry run
//	go run ./internal/tools/release -from 0.6.0 -write     # apply
//
// It prints "version=X.Y.Z" and "bump=<level>" (GitHub Actions output
// format); version is empty when there is nothing to release.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout))
}

func run(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("release", flag.ContinueOnError)
	fs.SetOutput(out)
	changelog := fs.String("changelog", "CHANGELOG.md", "changelog path")
	from := fs.String("from", "", "current version, e.g. 0.6.0 (required)")
	bump := fs.String("bump", "auto", "auto, major, minor or patch")
	date := fs.String("date", time.Now().UTC().Format("2006-01-02"), "release date")
	files := fs.String("files", "README.md,docs/versioning.md", "comma-separated files whose version references are updated")
	write := fs.Bool("write", false, "write the changes (default: dry run)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if err := release(out, *changelog, *from, *bump, *date, *files, *write); err != nil {
		fmt.Fprintln(out, "release:", err)
		return 1
	}
	return 0
}

func release(out io.Writer, changelogPath, from, bump, date, files string, write bool) error {
	cur, err := ParseVersion(strings.TrimPrefix(from, "v"))
	if err != nil {
		return err
	}
	data, err := os.ReadFile(changelogPath)
	if err != nil {
		return err
	}
	text := string(data)
	sections, err := Unreleased(text)
	if err != nil {
		return err
	}
	level := Level(bump)
	if bump == "auto" {
		level = Decide(cur, sections)
	}
	if level == None {
		fmt.Fprintln(out, "version=")
		fmt.Fprintln(out, "bump=none")
		return nil
	}
	if level != Major && level != Minor && level != Patch {
		return fmt.Errorf("unknown bump %q", bump)
	}
	if len(sections) == 0 {
		return errors.New(`"Unreleased" has no entries to release`)
	}
	next := cur.Bump(level)
	newText, err := MoveUnreleased(text, cur, next, date)
	if err != nil {
		return err
	}
	if write {
		if err := os.WriteFile(changelogPath, []byte(newText), 0o644); err != nil {
			return err
		}
		for _, f := range strings.Split(files, ",") {
			if f = strings.TrimSpace(f); f == "" {
				continue
			}
			b, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			if err := os.WriteFile(f, []byte(ReplaceVersion(string(b), cur, next)), 0o644); err != nil {
				return err
			}
		}
	}
	fmt.Fprintf(out, "version=%s\n", next)
	fmt.Fprintf(out, "bump=%s\n", level)
	return nil
}

// Version is a release version without pre-release or build suffixes.
type Version struct{ Major, Minor, Patch int }

var versionRe = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)

// ParseVersion parses "X.Y.Z".
func ParseVersion(s string) (Version, error) {
	m := versionRe.FindStringSubmatch(s)
	if m == nil {
		return Version{}, fmt.Errorf("invalid version %q, want X.Y.Z", s)
	}
	a, _ := strconv.Atoi(m[1])
	b, _ := strconv.Atoi(m[2])
	c, _ := strconv.Atoi(m[3])
	return Version{a, b, c}, nil
}

func (v Version) String() string { return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch) }

// Bump returns the next version for a level.
func (v Version) Bump(l Level) Version {
	switch l {
	case Major:
		return Version{v.Major + 1, 0, 0}
	case Minor:
		return Version{v.Major, v.Minor + 1, 0}
	default:
		return Version{v.Major, v.Minor, v.Patch + 1}
	}
}

// Level is the part of the version a release raises.
type Level string

// Levels.
const (
	None  Level = "none"
	Patch Level = "patch"
	Minor Level = "minor"
	Major Level = "major"
)

// Sections maps a Keep a Changelog heading ("Added", "Fixed", ...) of the
// "Unreleased" section to its entries.
type Sections map[string][]string

// Unreleased returns the entries of the "Unreleased" section by heading.
func Unreleased(text string) (Sections, error) {
	lines := strings.Split(text, "\n")
	start := -1
	for i, l := range lines {
		if strings.HasPrefix(l, "## [Unreleased]") {
			start = i
			break
		}
	}
	if start < 0 {
		return nil, errors.New(`CHANGELOG has no "## [Unreleased]" section`)
	}
	out := Sections{}
	heading := ""
	for _, l := range lines[start+1:] {
		if strings.HasPrefix(l, "## ") || strings.HasPrefix(l, "[Unreleased]: ") {
			break
		}
		if h, ok := strings.CutPrefix(l, "### "); ok {
			heading = strings.TrimSpace(h)
			continue
		}
		if strings.HasPrefix(l, "- ") {
			out[heading] = append(out[heading], strings.TrimPrefix(l, "- "))
		} else if n := len(out[heading]); n > 0 && strings.TrimSpace(l) != "" {
			out[heading][n-1] += " " + strings.TrimSpace(l)
		}
	}
	return out, nil
}

// Decide picks the level from the kinds of changes, following
// docs/versioning.md: only "Fixed" and "Security" entries make a patch
// release; anything else makes a minor release. From 1.0 on, "Removed"
// entries and entries marked **Breaking** make a major release; before 1.0
// breaking changes go into a minor release.
func Decide(v Version, s Sections) Level {
	level := None
	raise := func(l Level) {
		if rank(l) > rank(level) {
			level = l
		}
	}
	for heading, entries := range s {
		if len(entries) == 0 {
			continue
		}
		switch heading {
		case "Fixed", "Security":
			raise(Patch)
		default:
			raise(Minor)
		}
		if v.Major >= 1 {
			if heading == "Removed" {
				raise(Major)
			}
			for _, e := range entries {
				if strings.Contains(e, "**Breaking**") {
					raise(Major)
				}
			}
		}
	}
	return level
}

func rank(l Level) int {
	switch l {
	case Patch:
		return 1
	case Minor:
		return 2
	case Major:
		return 3
	}
	return 0
}

var unreleasedLinkRe = regexp.MustCompile(`(?m)^\[Unreleased\]: (\S+)/compare/v\S+\.\.\.HEAD$`)

// MoveUnreleased moves the "Unreleased" entries to a "## [next] - date"
// section and updates the comparison links at the bottom.
func MoveUnreleased(text string, cur, next Version, date string) (string, error) {
	const header = "## [Unreleased]\n"
	i := strings.Index(text, header)
	if i < 0 {
		return "", errors.New(`CHANGELOG has no "## [Unreleased]" section`)
	}
	if strings.Contains(text, "## ["+next.String()+"]") {
		return "", fmt.Errorf("CHANGELOG already has a section for %s", next)
	}
	rest := strings.TrimLeft(text[i+len(header):], "\n")
	text = text[:i] + header + "\n## [" + next.String() + "] - " + date + "\n\n" + rest
	m := unreleasedLinkRe.FindStringSubmatch(text)
	if m == nil {
		return "", errors.New(`CHANGELOG has no "[Unreleased]: <repo>/compare/vX.Y.Z...HEAD" link`)
	}
	repo := m[1]
	links := fmt.Sprintf("[Unreleased]: %s/compare/v%s...HEAD\n[%s]: %s/compare/v%s...v%s", repo, next, next, repo, cur, next)
	return strings.Replace(text, m[0], links, 1), nil
}

// ReplaceVersion updates references to the current release in docs: image
// tags, go install, the version= of install snippets and `deepward X.Y.Z`.
func ReplaceVersion(text string, cur, next Version) string {
	c, n := cur.String(), next.String()
	return strings.NewReplacer(
		"deepward:"+c, "deepward:"+n,
		"@v"+c, "@v"+n,
		"v="+c, "v="+n,
		"deepward "+c+" ", "deepward "+n+" ",
	).Replace(text)
}
