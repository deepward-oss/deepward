package deps

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Compatibility lines group the versions that a package's own versioning
// promises to keep compatible: the first numeric segment for Maven, NuGet
// and Go, and the semver caret line for npm and crates.io ("2", "0.4",
// "0.0.3"). A move to another line is a major upgrade for that package.

// Line returns the compatibility line of a version, or ok=false when the
// version has no numeric prefix.
func Line(eco Ecosystem, version string) (string, bool) {
	v, err := ParseVersion(eco, version)
	if err != nil {
		return "", false
	}
	return lineOf(v)
}

func lineOf(v Version) (string, bool) {
	major, minor, patch, ok := v.Segments()
	if !ok {
		return "", false
	}
	if v.eco != NPM && v.eco != CratesIO {
		return strconv.Itoa(major), true
	}
	switch {
	case major > 0:
		return strconv.Itoa(major), true
	case minor > 0:
		return "0." + strconv.Itoa(minor), true
	default:
		return "0.0." + strconv.Itoa(patch), true
	}
}

// SameLine reports whether the resolved version of a package is on the
// compatibility line that a requested version or range asks for. A range
// with an explicit upper bound that contains resolved is compatible;
// otherwise the lowest lower bound of the range is compared with resolved.
// A range without any lower bound (such as "*") is compatible with every
// version. known is false when either value cannot be parsed.
func SameLine(eco Ecosystem, requested, resolved string) (same, known bool) {
	req, err := ParseRequirement(eco, requested)
	if err != nil {
		return false, false
	}
	v, err := ParseVersion(eco, resolved)
	if err != nil {
		return false, false
	}
	return req.SameLine(v)
}

// RequestedLine returns the compatibility line of the lowest lower bound of
// a requested version or range, or ok=false when it has none or cannot be
// parsed.
func RequestedLine(eco Ecosystem, requested string) (string, bool) {
	req, err := ParseRequirement(eco, requested)
	if err != nil {
		return "", false
	}
	low, ok := req.lowest()
	if !ok {
		return "", false
	}
	return lineOf(low)
}

// Requirement is a parsed requested version or range: a union of intervals.
type Requirement struct {
	eco  Ecosystem
	alts []interval
}

// interval is a version interval; nil bounds are open.
type interval struct {
	lower, upper         *Version
	lowerIncl, upperIncl bool
}

func (i interval) contains(v Version) bool {
	if i.lower != nil {
		c := v.Compare(*i.lower)
		if c < 0 || (c == 0 && !i.lowerIncl) {
			return false
		}
	}
	if i.upper != nil {
		c := v.Compare(*i.upper)
		if c > 0 || (c == 0 && !i.upperIncl) {
			return false
		}
	}
	return true
}

// Contains reports whether v satisfies the requirement.
func (r Requirement) Contains(v Version) bool {
	for _, i := range r.alts {
		if i.contains(v) {
			return true
		}
	}
	return false
}

// Highest returns the highest of the versions (raw strings in the
// requirement's ecosystem) that satisfy the requirement, skipping
// prereleases, as a fresh resolution picks; ok is false if none does.
func (r Requirement) Highest(versions []string) (string, bool) {
	var best *Version
	raw := ""
	for _, s := range versions {
		v, err := ParseVersion(r.eco, s)
		if err != nil || v.IsPrerelease() || !r.Contains(v) {
			continue
		}
		if best == nil || best.Less(v) {
			best, raw = &v, s
		}
	}
	return raw, best != nil
}

// SameLine reports whether v is on the line the requirement asks for; see
// the package-level SameLine.
func (r Requirement) SameLine(v Version) (same, known bool) {
	line, ok := lineOf(v)
	if !ok {
		return false, false
	}
	for _, alt := range r.alts {
		if alt.lower == nil && alt.upper == nil {
			return true, true
		}
		if alt.upper != nil && alt.contains(v) {
			return true, true
		}
	}
	low, ok := r.lowest()
	if !ok {
		// Only upper bounds, none of which contains v.
		return false, true
	}
	want, ok := lineOf(low)
	if !ok {
		return false, false
	}
	return want == line, true
}

func (r Requirement) lowest() (Version, bool) {
	var low *Version
	for _, alt := range r.alts {
		if alt.lower != nil && (low == nil || alt.lower.Less(*low)) {
			low = alt.lower
		}
	}
	if low == nil {
		return Version{}, false
	}
	return *low, true
}

// ParseRequirement parses a requested version or range in the ecosystem's
// syntax: npm and Cargo semver ranges (including npm aliases "npm:name@^1"),
// Maven and NuGet versions and interval notation ("[1.0,2.0)"), and Go
// minimum versions.
func ParseRequirement(eco Ecosystem, s string) (Requirement, error) {
	s = strings.TrimSpace(s)
	if s == "" || strings.Contains(s, "${") {
		return Requirement{}, fmt.Errorf("unusable %s requirement %q", eco, s)
	}
	var (
		alts []interval
		err  error
	)
	switch eco {
	case NPM:
		alts, err = parseNPMRange(s)
	case CratesIO:
		alts, err = parseCargoRange(s)
	case Maven, NuGet:
		alts, err = parseIntervals(eco, s)
	case Go:
		var v Version
		if v, err = ParseVersion(eco, s); err == nil {
			alts = []interval{{lower: &v, lowerIncl: true}}
		}
	default:
		err = fmt.Errorf("unsupported ecosystem %q", eco)
	}
	if err != nil {
		return Requirement{}, err
	}
	return Requirement{eco: eco, alts: alts}, nil
}

// parseIntervals parses Maven and NuGet requirements: a bare version (a
// minimum for NuGet, a soft requirement for Maven) or one or more interval
// sets such as "[1.0,2.0)", "(,1.0]", "[1.5]" or "[9.0.1, )".
func parseIntervals(eco Ecosystem, s string) ([]interval, error) {
	if s[0] != '[' && s[0] != '(' {
		v, err := ParseVersion(eco, s)
		if err != nil {
			return nil, err
		}
		return []interval{{lower: &v, lowerIncl: true}}, nil
	}
	var out []interval
	rest := s
	for rest != "" {
		rest = strings.TrimLeft(rest, " ,")
		if rest == "" {
			break
		}
		if rest[0] != '[' && rest[0] != '(' {
			return nil, fmt.Errorf("range %q: expected [ or (", s)
		}
		end := strings.IndexAny(rest, "])")
		if end < 0 {
			return nil, fmt.Errorf("range %q: unclosed interval", s)
		}
		body := rest[1:end]
		iv := interval{lowerIncl: rest[0] == '[', upperIncl: rest[end] == ']'}
		lo, hi, two := strings.Cut(body, ",")
		lo, hi = strings.TrimSpace(lo), strings.TrimSpace(hi)
		if !two {
			hi = lo
		}
		if lo != "" {
			v, err := ParseVersion(eco, lo)
			if err != nil {
				return nil, err
			}
			iv.lower = &v
		}
		if hi != "" {
			v, err := ParseVersion(eco, hi)
			if err != nil {
				return nil, err
			}
			iv.upper = &v
		}
		if iv.lower == nil && iv.upper == nil && !two {
			return nil, fmt.Errorf("range %q: empty interval", s)
		}
		out = append(out, iv)
		rest = rest[end+1:]
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("range %q: no intervals", s)
	}
	return out, nil
}

var (
	semverPartial = regexp.MustCompile(`^v?(\d+|[xX*])(?:\.(\d+|[xX*]))?(?:\.(\d+|[xX*]))?(-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)
	opSpace       = regexp.MustCompile(`(<=|>=|<|>|=|\^|~>|~)\s+`)
	npmSimple     = regexp.MustCompile(`^(\^|~|=|v)?\s*(\d+(?:\.\d+){0,2}(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?)$`)
)

// SimpleNPMRange splits a single-version npm range ("^1.2.3", "~1.2",
// "=1.0.0", "1.2.3", "v1.2.3") into its operator ("", "^", "~", "=" or "v")
// and version; ok is false for any other range.
func SimpleNPMRange(r string) (op, version string, ok bool) {
	m := npmSimple.FindStringSubmatch(strings.TrimSpace(r))
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// partial is a possibly incomplete semver version ("1", "1.2", "1.x").
type partial struct {
	eco Ecosystem
	n   [3]int
	set int // number of numeric components given
	pre string
}

func parsePartial(eco Ecosystem, s string) (partial, error) {
	m := semverPartial.FindStringSubmatch(strings.TrimPrefix(s, "="))
	if m == nil {
		return partial{}, fmt.Errorf("invalid version %q", s)
	}
	p := partial{eco: eco}
	for i := 0; i < 3; i++ {
		c := m[i+1]
		if c == "" || c == "x" || c == "X" || c == "*" {
			break
		}
		p.n[i], _ = strconv.Atoi(c)
		p.set++
	}
	if p.set == 3 {
		p.pre = m[4]
	}
	return p, nil
}

func (p partial) version(pre string) *Version {
	s := fmt.Sprintf("%d.%d.%d%s", p.n[0], p.n[1], p.n[2], pre)
	v := MustParseVersion(p.eco, s)
	return &v
}

// bump returns the first version after the partial's own line at component
// i (0 major, 1 minor, 2 patch), as an exclusive upper bound.
func (p partial) bump(i int) *Version {
	q := partial{eco: p.eco, set: 3}
	copy(q.n[:i+1], p.n[:i+1])
	q.n[i]++
	return q.version("-0")
}

func (p partial) exact() *Version { return p.version(p.pre) }

// parseNPMRange parses an npm range: "||" alternatives of space-separated
// comparators, hyphen ranges, x-ranges, tilde and caret ranges.
func parseNPMRange(s string) ([]interval, error) {
	if rest, ok := strings.CutPrefix(s, "npm:"); ok {
		s = rest
		if i := strings.LastIndex(s, "@"); i > 0 {
			s = s[i+1:]
		}
	}
	var out []interval
	for _, alt := range strings.Split(s, "||") {
		alt = strings.TrimSpace(opSpace.ReplaceAllString(alt, "$1"))
		iv, err := npmAlternative(NPM, alt)
		if err != nil {
			return nil, fmt.Errorf("npm range %q: %w", s, err)
		}
		out = append(out, iv)
	}
	return out, nil
}

func npmAlternative(eco Ecosystem, alt string) (interval, error) {
	if alt == "" || alt == "*" || alt == "x" || alt == "X" || alt == "latest" {
		if alt == "latest" {
			return interval{}, fmt.Errorf("dist-tag %q is not a range", alt)
		}
		return interval{}, nil
	}
	if lo, hi, ok := strings.Cut(alt, " - "); ok {
		var iv interval
		if err := applyComparator(eco, &iv, ">="+strings.TrimSpace(lo)); err != nil {
			return interval{}, err
		}
		if err := applyComparator(eco, &iv, "<="+strings.TrimSpace(hi)); err != nil {
			return interval{}, err
		}
		return iv, nil
	}
	var iv interval
	for _, c := range strings.Fields(alt) {
		if err := applyComparator(eco, &iv, c); err != nil {
			return interval{}, err
		}
	}
	return iv, nil
}

// parseCargoRange parses a Cargo version requirement: comma-separated
// comparators where a bare version means a caret requirement.
func parseCargoRange(s string) ([]interval, error) {
	s = opSpace.ReplaceAllString(s, "$1")
	var iv interval
	for _, c := range strings.Split(s, ",") {
		c = strings.TrimSpace(c)
		if c == "" {
			return nil, fmt.Errorf("cargo requirement %q: empty comparator", s)
		}
		if c[0] >= '0' && c[0] <= '9' {
			c = "^" + c
		}
		if err := applyComparator(CratesIO, &iv, c); err != nil {
			return nil, fmt.Errorf("cargo requirement %q: %w", s, err)
		}
	}
	return []interval{iv}, nil
}

// applyComparator narrows iv by one comparator.
func applyComparator(eco Ecosystem, iv *interval, c string) error {
	op := ""
	for _, o := range []string{"<=", ">=", "~>", "<", ">", "=", "^", "~"} {
		if strings.HasPrefix(c, o) {
			op, c = o, c[len(o):]
			break
		}
	}
	if c == "*" || c == "x" || c == "X" {
		return nil
	}
	p, err := parsePartial(eco, c)
	if err != nil {
		return err
	}
	setLow := func(v *Version, incl bool) {
		if iv.lower == nil || v.Compare(*iv.lower) > 0 {
			iv.lower, iv.lowerIncl = v, incl
		}
	}
	setHigh := func(v *Version, incl bool) {
		if iv.upper == nil || v.Compare(*iv.upper) < 0 {
			iv.upper, iv.upperIncl = v, incl
		}
	}
	switch op {
	case "", "=":
		if p.set == 3 {
			setLow(p.exact(), true)
			setHigh(p.exact(), true)
			return nil
		}
		setLow(p.version(""), true)
		if p.set > 0 {
			setHigh(p.bump(p.set-1), false)
		}
	case ">=":
		setLow(p.version(p.pre), true)
	case ">":
		if p.set == 3 {
			setLow(p.exact(), false)
		} else if p.set > 0 {
			setLow(p.bump(p.set-1), true)
		}
	case "<":
		if p.set == 3 {
			setHigh(p.exact(), false)
		} else {
			setHigh(p.version("-0"), false)
		}
	case "<=":
		if p.set == 3 {
			setHigh(p.exact(), true)
		} else if p.set > 0 {
			setHigh(p.bump(p.set-1), false)
		}
	case "~", "~>":
		setLow(p.version(p.pre), true)
		switch p.set {
		case 0:
		case 1:
			setHigh(p.bump(0), false)
		default:
			setHigh(p.bump(1), false)
		}
	case "^":
		setLow(p.version(p.pre), true)
		switch {
		case p.set == 0:
		case p.n[0] > 0 || p.set == 1:
			setHigh(p.bump(0), false)
		case p.n[1] > 0 || p.set == 2:
			setHigh(p.bump(1), false)
		default:
			setHigh(p.bump(2), false)
		}
	}
	return nil
}
