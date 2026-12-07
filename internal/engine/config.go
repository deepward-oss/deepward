// Package engine is the run engine: plugin registry and configuration
// binding, the fact store, the scan and fix pipelines and the quality gate.
// It knows only the contracts in pkg/sdk, never concrete plugins.
package engine

import (
	"errors"
	"fmt"

	"gopkg.in/yaml.v3"

	"github.com/deepward-oss/deepward/pkg/sdk"
)

// Config is the engine-relevant part of deepward.yaml.
type Config struct {
	Exclude []string     `yaml:"exclude"`
	FailOn  sdk.Severity `yaml:"failOn"`
	Ignore  []IgnoreRule `yaml:"ignore"`
	// Plugins holds raw plugins.<id> sections; they are decoded into each
	// plugin's own configuration struct.
	Plugins map[string]yaml.Node `yaml:"plugins"`
	// Tools holds per-tool settings (used by the toolchain).
	Tools map[string]sdk.ToolSettings `yaml:"tools"`
	// Ecosystems holds per-ecosystem add-ons and setup steps.
	Ecosystems map[string]EcosystemConfig `yaml:"ecosystems"`
	// Projects holds per-project settings keyed by project directory.
	Projects map[string]ProjectConfig `yaml:"projects"`
	// Integrations holds raw config-defined integrations (see internal/integrations).
	Integrations map[string]yaml.Node `yaml:"integrations"`
	Fix          FixConfig            `yaml:"fix"`
	Platform     PlatformSettings     `yaml:"platform"`
	Output       OutputConfig         `yaml:"output"`
	Log          LogConfig            `yaml:"log"`
	Cache        CacheConfig          `yaml:"cache"`
	Offline      bool                 `yaml:"offline"`
	// PluginTimeout bounds every plugin call (default 30m).
	PluginTimeout sdk.Duration `yaml:"pluginTimeout"`
	// Concurrency is the number of analyzer invocations run in parallel.
	Concurrency int `yaml:"concurrency"`
	// AllowPartial makes project failures non-fatal for the exit code.
	AllowPartial bool `yaml:"allowPartial"`
}

// IgnoreRule suppresses findings.
type IgnoreRule struct {
	// ID is a rule ID or alias (e.g. CVE-2022-1471).
	ID string `yaml:"id"`
	// PURL optionally restricts the rule to packages matching this purl or
	// glob pattern (without version), e.g. "pkg:maven/org.yaml/*".
	PURL string `yaml:"purl"`
	// Analyzer optionally restricts the rule to one analyzer.
	Analyzer string    `yaml:"analyzer"`
	Reason   string    `yaml:"reason"`
	Expires  *sdk.Date `yaml:"expires"`
}

// EcosystemConfig configures one ecosystem plugin.
type EcosystemConfig struct {
	Addons map[string]sdk.Addon `yaml:"addons"`
	Setup  []SetupStep          `yaml:"setup"`
}

// ProjectConfig configures one project (keyed by its directory).
type ProjectConfig struct {
	Setup []SetupStep `yaml:"setup"`
}

// SetupStep is a command run before facts are produced for a project.
type SetupStep struct {
	Tool string            `yaml:"tool"`
	Args []string          `yaml:"args"`
	Env  map[string]string `yaml:"env"`
	// Dir is relative to the project directory (default: the project directory).
	Dir string `yaml:"dir"`
}

// FixConfig configures the fix pipeline.
type FixConfig struct {
	// Branch is the branch name template; see DefaultBranchTemplate.
	Branch string `yaml:"branch"`
	// Grouping selects how fixes are split into change requests when no
	// group rule matches: package (default), type or project.
	Grouping       string      `yaml:"grouping" enum:"package,type,project"`
	Limit          *int        `yaml:"limit"`
	Labels         []string    `yaml:"labels"`
	SecurityLabels []string    `yaml:"securityLabels"`
	Groups         []GroupRule `yaml:"groups"`
	// MaxCandidates bounds the ancestor upgrade trial per finding.
	MaxCandidates int `yaml:"maxCandidates"`
	// TargetBranch overrides the detected default branch.
	TargetBranch string `yaml:"targetBranch"`
	// MinSeverity limits fixes to findings at or above this severity.
	// Updates of outdated dependencies have no severity, so any value leaves
	// them out. Empty: findings of every severity.
	MinSeverity sdk.Severity `yaml:"minSeverity"`
	// Kinds limits fixes to findings of these kinds (vulnerability,
	// outdated, ...). Empty: every kind.
	Kinds []sdk.FindingKind `yaml:"kinds"`
	// Concurrency is the number of change groups verified in parallel, each
	// in its own copy of the project (default 2).
	Concurrency int `yaml:"concurrency"`
	// Transitive decides what is tried first for a vulnerable transitive
	// dependency: "upgrade" (default) upgrades the direct dependency that
	// brings it, "pin" pins its version. The other is tried when the first
	// does not pass verification.
	Transitive string `yaml:"transitive" enum:"upgrade,pin"`
	// Verify selects how changes are verified: "batch" (default) verifies
	// independent changes of several change requests in one graph rebuild,
	// "each" rebuilds the graph for every alternative.
	Verify string `yaml:"verify" enum:"batch,each"`
	// Title holds change request title patterns per kind of request.
	Title TitleConfig `yaml:"title"`
	// PostTasks run once per change request, after its changes are verified
	// and before they are committed.
	PostTasks []PostTask `yaml:"postTasks"`
	// Unverified decides what happens to changes whose verification found
	// the targeted findings still reported.
	Unverified UnverifiedConfig `yaml:"unverified"`
	// Guarded decides what happens to targets whose alternatives were all
	// rejected by guards.
	Guarded GuardedConfig `yaml:"guarded"`
	// Guards lists analyzers whose findings reject a change during
	// verification when the scan before the fix did not have them (default:
	// [major-version-conflicts]; [] turns guards off).
	Guards *[]string `yaml:"guards"`
}

// DefaultGuards is the default of fix.guards.
var DefaultGuards = []string{"major-version-conflicts"}

// GuardIDs returns fix.guards with its default applied.
func (c FixConfig) GuardIDs() []string {
	if c.Guards == nil {
		return append([]string(nil), DefaultGuards...)
	}
	return append([]string(nil), *c.Guards...)
}

// UnverifiedConfig is fix.unverified.
type UnverifiedConfig struct {
	// Publish opens change requests, marked as unverified, for changes that
	// keep the project building but after which the targeted findings are
	// still reported (default false: they are only listed as failures).
	Publish bool `yaml:"publish"`
	// Labels are added to such requests (default: [deepward-unverified]).
	Labels []string `yaml:"labels"`
}

// DefaultUnverifiedLabels are the labels of unverified change requests.
var DefaultUnverifiedLabels = []string{"deepward-unverified"}

// GuardedConfig is fix.guarded.
type GuardedConfig struct {
	// Publish opens draft decision requests for targets whose alternatives
	// were all rejected by guards, with the first alternative that built and
	// cleared the targeted findings (default false: they are listed as
	// manual).
	Publish bool `yaml:"publish"`
	// Labels are added to decision requests (default:
	// [deepward-needs-decision]).
	Labels []string `yaml:"labels"`
	// Limit is the number of open decision requests (default 3), counted
	// apart from fix.limit.
	Limit *int `yaml:"limit"`
}

// DefaultGuardedLabels are the labels of decision requests.
var DefaultGuardedLabels = []string{"deepward-needs-decision"}

// DefaultGuardedLimit is the default number of open decision requests.
const DefaultGuardedLimit = 3

// GuardedLabels returns fix.guarded.labels with its default applied.
func (c FixConfig) GuardedLabels() []string {
	if len(c.Guarded.Labels) == 0 {
		return append([]string(nil), DefaultGuardedLabels...)
	}
	return append([]string(nil), c.Guarded.Labels...)
}

// GuardedLimit returns fix.guarded.limit with its default applied.
func (c FixConfig) GuardedLimit() int {
	if c.Guarded.Limit == nil {
		return DefaultGuardedLimit
	}
	return *c.Guarded.Limit
}

// Values of fix.transitive.
const (
	TransitivePin     = "pin"
	TransitiveUpgrade = "upgrade"
)

// Values of fix.verify.
const (
	VerifyBatch = "batch"
	VerifyEach  = "each"
)

// VerifyMode returns fix.verify with its default applied.
func (c FixConfig) VerifyMode() string {
	if c.Verify == "" {
		return VerifyBatch
	}
	return c.Verify
}

// DefaultFixConcurrency is the default of fix.concurrency.
const DefaultFixConcurrency = 2

// LogConfig configures the diagnostics written to stderr.
type LogConfig struct {
	// Level is the minimum level: debug, info (default), warn or error.
	// --quiet raises it to warn.
	Level string `yaml:"level" enum:"debug,info,warn,error"`
	// Format is text (default) or json; --log-format overrides it.
	Format string `yaml:"format" enum:"text,json"`
	// Progress logs what scan and fix are doing at info level: projects,
	// dependency graphs, analyzers and every fix being verified, with
	// durations (default true).
	Progress *bool `yaml:"progress"`
}

// ProgressEnabled reports whether progress lines are logged.
func (c LogConfig) ProgressEnabled() bool { return c.Progress == nil || *c.Progress }

// GroupRule groups updates into one change request.
type GroupRule struct {
	Name string `yaml:"name"`
	// Match is a purl glob pattern (without version).
	Match []string `yaml:"match"`
}

// PlatformSettings selects the hosting platform.
type PlatformSettings struct {
	Type   string `yaml:"type"`
	APIURL string `yaml:"apiUrl"`
	Repo   string `yaml:"repo"`
}

// OutputConfig selects report formats and directory.
type OutputConfig struct {
	Dir     string   `yaml:"dir"`
	Formats []string `yaml:"formats"`
}

// CacheConfig configures the on-disk cache.
type CacheConfig struct {
	Dir string       `yaml:"dir"`
	TTL sdk.Duration `yaml:"ttl"`
}

// Validate checks engine-level settings that do not depend on plugins.
func (c *Config) Validate() error {
	var errs []error
	if c.FailOn != "" {
		if _, err := sdk.ParseSeverity(string(c.FailOn)); err != nil {
			errs = append(errs, fmt.Errorf("failOn: %w", err))
		}
	}
	for i, r := range c.Ignore {
		if r.ID == "" {
			errs = append(errs, fmt.Errorf("ignore[%d].id is required", i))
		}
		if r.Reason == "" {
			errs = append(errs, fmt.Errorf("ignore[%d].reason is required", i))
		}
	}
	for name, eco := range c.Ecosystems {
		for i, s := range eco.Setup {
			if s.Tool == "" {
				errs = append(errs, fmt.Errorf("ecosystems.%s.setup[%d].tool is required", name, i))
			}
		}
	}
	for dir, p := range c.Projects {
		for i, s := range p.Setup {
			if s.Tool == "" {
				errs = append(errs, fmt.Errorf("projects.%s.setup[%d].tool is required", dir, i))
			}
		}
	}
	if c.Concurrency < 0 {
		errs = append(errs, errors.New("concurrency must be >= 0"))
	}
	if c.Fix.Limit != nil && *c.Fix.Limit < 0 {
		errs = append(errs, errors.New("fix.limit must be >= 0"))
	}
	if c.Fix.Guarded.Limit != nil && *c.Fix.Guarded.Limit < 0 {
		errs = append(errs, errors.New("fix.guarded.limit must be >= 0"))
	}
	for i, g := range c.Fix.Groups {
		if g.Name == "" || len(g.Match) == 0 {
			errs = append(errs, fmt.Errorf("fix.groups[%d] needs a name and at least one match pattern", i))
		}
	}
	if c.Fix.Branch != "" {
		if err := ValidateBranchTemplate(c.Fix.Branch); err != nil {
			errs = append(errs, fmt.Errorf("fix.branch: %w", err))
		}
	}
	if c.Fix.MinSeverity != "" {
		if _, err := sdk.ParseSeverity(string(c.Fix.MinSeverity)); err != nil {
			errs = append(errs, fmt.Errorf("fix.minSeverity: %w", err))
		}
	}
	for i, k := range c.Fix.Kinds {
		if k == "" {
			errs = append(errs, fmt.Errorf("fix.kinds[%d] is empty", i))
		}
	}
	if c.Fix.Concurrency < 0 {
		errs = append(errs, errors.New("fix.concurrency must be >= 0"))
	}
	errs = append(errs, c.Fix.Title.validate()...)
	switch c.Fix.Transitive {
	case "", TransitivePin, TransitiveUpgrade:
	default:
		errs = append(errs, fmt.Errorf("fix.transitive: %q is not one of %s, %s", c.Fix.Transitive, TransitivePin, TransitiveUpgrade))
	}
	switch c.Fix.Verify {
	case "", VerifyBatch, VerifyEach:
	default:
		errs = append(errs, fmt.Errorf("fix.verify: %q is not one of %s, %s", c.Fix.Verify, VerifyBatch, VerifyEach))
	}
	for i, t := range c.Fix.PostTasks {
		if t.Tool == "" {
			errs = append(errs, fmt.Errorf("fix.postTasks[%d].tool is required", i))
		}
		if _, err := compileGlobs(t.Files); err != nil {
			errs = append(errs, fmt.Errorf("fix.postTasks[%d].files: %w", i, err))
		}
	}
	switch c.Log.Level {
	case "", "debug", "info", "warn", "error":
	default:
		errs = append(errs, fmt.Errorf("log.level: %q is not one of debug, info, warn, error", c.Log.Level))
	}
	switch c.Log.Format {
	case "", "text", "json":
	default:
		errs = append(errs, fmt.Errorf("log.format: %q is not one of text, json", c.Log.Format))
	}
	switch c.Fix.Grouping {
	case "", GroupingPackage, GroupingType, GroupingProject:
	default:
		errs = append(errs, fmt.Errorf("fix.grouping: %q is not one of %s, %s, %s", c.Fix.Grouping, GroupingPackage, GroupingType, GroupingProject))
	}
	return errors.Join(errs...)
}
