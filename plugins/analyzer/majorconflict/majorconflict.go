// Package majorconflict is the major-version-conflicts analyzer: it reports
// packages whose resolved version is on another compatibility line (major
// version) than a library that depends on them asks for. Such a library was
// built against the other major, so it may fail at run time with missing
// classes or methods even when the project resolves and compiles.
package majorconflict

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"

	"github.com/deepward-oss/deepward/pkg/sdk"
	"github.com/deepward-oss/deepward/pkg/sdk/deps"
)

// ID is the plugin ID.
const ID = "major-version-conflicts"

// Rule is the rule of every finding.
const Rule = "major-version-conflict"

// maxPaths bounds the dependency paths reported per finding.
const maxPaths = 5

// Analyzer reports major version conflicts.
type Analyzer struct {
	host sdk.Host
	mu   sync.Mutex
	warn []sdk.Warning
}

func init() { sdk.Register(New()) }

// New returns the analyzer.
func New() *Analyzer { return &Analyzer{} }

// Info implements sdk.Plugin.
func (a *Analyzer) Info() sdk.Info {
	return sdk.Info{ID: ID, Kind: sdk.KindAnalyzer, Version: sdk.BuiltinVersion,
		Description: "Reports packages resolved to another major version than a library that depends on them asks for"}
}

// Init implements sdk.Initializer. A run starts without the warnings of an
// earlier run in the same process.
func (a *Analyzer) Init(_ context.Context, h sdk.Host) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.host, a.warn = h, nil
	return nil
}

// Scope implements sdk.Analyzer.
func (a *Analyzer) Scope() sdk.AnalyzerScope { return sdk.ScopeProject }

// Requires implements sdk.Analyzer.
func (a *Analyzer) Requires() []string { return []string{deps.FactDependencyGraph} }

// Warnings implements sdk.WarningReporter.
func (a *Analyzer) Warnings() []sdk.Warning {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]sdk.Warning{}, a.warn...)
}

func (a *Analyzer) registry(ecosystem string) deps.VersionRegistry {
	if a.host == nil {
		return nil
	}
	for _, p := range a.host.Plugins(sdk.KindEcosystem) {
		if p.Info().ID == ecosystem {
			if r, ok := p.(deps.VersionRegistry); ok {
				return r
			}
		}
	}
	return nil
}

// Analyze implements sdk.Analyzer.
func (a *Analyzer) Analyze(ctx context.Context, req sdk.AnalyzeRequest) ([]sdk.Finding, error) {
	if req.Project == nil {
		return nil, nil
	}
	g, err := sdk.GetFact(ctx, req.Facts, deps.GraphKey)
	if err != nil {
		return nil, err
	}
	registry := a.registry(req.Project.Ecosystem)
	var (
		out     []sdk.Finding
		unknown int
		reason  error
	)
	for _, n := range g.Packages() {
		// Cargo keeps every requirement on a semver-compatible line, so no
		// conflict can exist.
		if n.Ecosystem == deps.CratesIO {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, r := range deps.RequestedBy(ctx, *req.Project, g, registry, n.ID) {
			if r.Requested == "" {
				unknown++
				if reason == nil {
					reason = r.Err
				}
				continue
			}
			same, known := deps.SameLine(n.Ecosystem, r.Requested, n.Version)
			if !known || same {
				continue
			}
			out = append(out, finding(req, g, n, r))
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if unknown > 0 {
		msg := fmt.Sprintf("%d dependency edges were not checked for major version conflicts because the version the parent asks for is unknown", unknown)
		if reason != nil {
			msg += fmt.Sprintf(" (for example: %v)", reason)
		}
		a.addWarning(sdk.Warning{Code: "requested-version-unknown", Project: req.Project.ID, Message: msg})
	}
	return out, nil
}

var _ sdk.GuardAdvisor = (*Analyzer)(nil)

// Advise implements sdk.GuardAdvisor from the finding's properties and
// location only: upgrade the parent to a release on the resolved line, or
// allow the conflict with an ignore rule.
func (a *Analyzer) Advise(_ context.Context, f sdk.Finding) ([]string, error) {
	if f.Rule != Rule {
		return nil, nil
	}
	pkg, _ := f.Properties["package"].(map[string]any)
	parent, _ := f.Properties["parent"].(map[string]any)
	name, _ := pkg["name"].(string)
	parentName, _ := parent["name"].(string)
	parentVersion, _ := parent["version"].(string)
	line, _ := f.Properties["resolvedLine"].(string)
	if name == "" || parentName == "" || line == "" {
		return nil, nil
	}
	var purl string
	if p := f.PrimaryPackage(); p != nil {
		purl = withoutVersion(p.PURL)
	}
	out := []string{fmt.Sprintf("Upgrade `%s` (now %s) to a release that asks for `%s` %s.x, then run `deepward fix` again.",
		parentName, parentVersion, name, line)}
	if purl != "" {
		out = append(out, fmt.Sprintf("If `%s` %s works with `%s` %s.x, allow the conflict in `deepward.yaml` and merge this request:\n\n"+
			"```yaml\nignore:\n  - id: %s\n    purl: %s\n    reason: %s %s works with %s %s.x\n```",
			parentName, parentVersion, name, line, Rule, purl, parentName, parentVersion, name, line))
	}
	return out, nil
}

// Message returns the message of a conflict finding.
func Message(pkg, resolved, parent, parentVersion, requested string) string {
	return fmt.Sprintf("%s %s is resolved, but %s %s asks for %s", pkg, resolved, parent, parentVersion, requested)
}

func finding(req sdk.AnalyzeRequest, g *deps.Graph, n deps.Node, r deps.Request) sdk.Finding {
	resolvedLine, _ := deps.Line(n.Ecosystem, n.Version)
	requestedLine, _ := deps.RequestedLine(n.Ecosystem, r.Requested)
	source := "dependency graph"
	if r.FromRegistry {
		source = "published metadata"
	}
	f := sdk.Finding{
		Analyzer: ID, Rule: Rule, Kind: sdk.KindCompatibility, Severity: sdk.SeverityLow,
		Title:    "major version conflict",
		Message:  Message(n.Name, n.Version, r.Parent.Name, r.Parent.Version, r.Requested),
		Project:  req.Project.ID,
		NotBuilt: n.Scope == deps.ScopeNotBuilt,
		Locations: []sdk.Location{{Package: &sdk.PackageLocation{PURL: n.ID, Paths: g.Paths(n.ID, maxPaths),
			Direct: n.Direct, Scope: n.Scope, Modules: g.ModuleRefs(n.ID)}}},
		Properties: map[string]any{
			"package":       map[string]any{"name": n.Name, "version": n.Version, "ecosystem": string(n.Ecosystem)},
			"parent":        map[string]any{"name": r.Parent.Name, "version": r.Parent.Version, "purl": r.Parent.ID},
			"requested":     r.Requested,
			"resolved":      n.Version,
			"requestedLine": requestedLine,
			"resolvedLine":  resolvedLine,
			"source":        source,
		},
	}
	f.Fingerprint = fingerprint(req.Project.ID, n, r.Parent, requestedLine, resolvedLine)
	return f
}

// fingerprint identifies a conflict by project, package, parent and the two
// compatibility lines, so that a move within the same lines keeps it.
func fingerprint(project string, n, parent deps.Node, requestedLine, resolvedLine string) string {
	parts := []string{ID, Rule, project, withoutVersion(n.ID), withoutVersion(parent.ID), requestedLine, resolvedLine}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:12])
}

func withoutVersion(id string) string {
	if i := strings.LastIndex(id, "@"); i > strings.LastIndex(id, "/") {
		return id[:i]
	}
	return id
}

// addWarning keeps one warning per project and code: verification scans of
// deepward fix analyze a project again.
func (a *Analyzer) addWarning(w sdk.Warning) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, old := range a.warn {
		if old.Project == w.Project && old.Code == w.Code {
			a.warn[i] = w
			return
		}
	}
	a.warn = append(a.warn, w)
}
