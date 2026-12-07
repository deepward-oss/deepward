package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// conflictPOM declares jackson-dataformat-yaml 2.15.0, which brings
// snakeyaml 1.33.
const conflictPOM = `<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0">
  <modelVersion>4.0.0</modelVersion>
  <groupId>com.acme</groupId>
  <artifactId>yaml-app</artifactId>
  <version>1.0.0</version>
  <dependencies>
    <dependency>
      <groupId>com.fasterxml.jackson.dataformat</groupId>
      <artifactId>jackson-dataformat-yaml</artifactId>
      <version>2.15.0</version>
    </dependency>
  </dependencies>
</project>
`

const conflictTree = `{"groupId":"com.acme","artifactId":"yaml-app","version":"1.0.0","type":"jar","scope":"","classifier":"","optional":"false","children":[
 {"groupId":"com.fasterxml.jackson.dataformat","artifactId":"jackson-dataformat-yaml","version":"2.15.0","type":"jar","scope":"compile","classifier":"","optional":"false","children":[
  {"groupId":"org.yaml","artifactId":"snakeyaml","version":"1.33","type":"jar","scope":"compile","classifier":"","optional":"false"}]}]}
`

// jacksonPOM is the published POM of jackson-dataformat-yaml 2.15.0 (the
// part the analyzers read).
const jacksonPOM = `<project xmlns="http://maven.apache.org/POM/4.0.0">
  <groupId>com.fasterxml.jackson.dataformat</groupId>
  <artifactId>jackson-dataformat-yaml</artifactId>
  <version>2.15.0</version>
  <dependencies>
    <dependency><groupId>org.yaml</groupId><artifactId>snakeyaml</artifactId><version>1.33</version></dependency>
  </dependencies>
</project>`

// toolTree adds com.acme:yaml-tool 1.0, a second library that asks for
// snakeyaml 1.x, to conflictTree.
const toolTree = `{"groupId":"com.acme","artifactId":"yaml-app","version":"1.0.0","type":"jar","scope":"","classifier":"","optional":"false","children":[
 {"groupId":"com.fasterxml.jackson.dataformat","artifactId":"jackson-dataformat-yaml","version":"2.15.0","type":"jar","scope":"compile","classifier":"","optional":"false","children":[
  {"groupId":"org.yaml","artifactId":"snakeyaml","version":"1.33","type":"jar","scope":"compile","classifier":"","optional":"false"}]},
 {"groupId":"com.acme","artifactId":"yaml-tool","version":"1.0","type":"jar","scope":"compile","classifier":"","optional":"false","children":[
  {"groupId":"org.yaml","artifactId":"snakeyaml","version":"1.33","type":"jar","scope":"compile","classifier":"","optional":"false"}]}]}
`

const toolPOM = `<project xmlns="http://maven.apache.org/POM/4.0.0">
  <groupId>com.acme</groupId>
  <artifactId>yaml-tool</artifactId>
  <version>1.0</version>
  <dependencies>
    <dependency><groupId>org.yaml</groupId><artifactId>snakeyaml</artifactId><version>1.30</version></dependency>
  </dependencies>
</project>`

// decisionGitLab keeps merge requests for the decision request scenario.
type decisionGitLab struct {
	mu  sync.Mutex
	mrs []map[string]any
}

func (g *decisionGitLab) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	path := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v4/projects/team%2Fbilling")
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	q := r.URL.Query()
	switch {
	case r.Method == http.MethodGet && path == "/merge_requests":
		out := []map[string]any{}
		for i := len(g.mrs) - 1; i >= 0; i-- {
			m := g.mrs[i]
			if m["state"] == q.Get("state") && (q.Get("source_branch") == "" || m["source_branch"] == q.Get("source_branch")) {
				out = append(out, m)
			}
		}
		_ = json.NewEncoder(w).Encode(out)
	case r.Method == http.MethodPost && path == "/repository/commits":
		_, _ = w.Write([]byte(`{"id":"c1"}`))
	case r.Method == http.MethodPost && path == "/merge_requests":
		iid := len(g.mrs) + 1
		m := map[string]any{"iid": iid, "web_url": fmt.Sprintf("https://gitlab.example/team/billing/-/merge_requests/%d", iid), "title": body["title"],
			"description": body["description"], "source_branch": body["source_branch"], "target_branch": body["target_branch"], "state": "opened",
			"draft": strings.HasPrefix(body["title"].(string), "Draft: "), "labels": strings.Split(body["labels"].(string), ",")}
		g.mrs = append(g.mrs, m)
		_ = json.NewEncoder(w).Encode(m)
	default:
		http.NotFound(w, r)
	}
}

// conflictServers serve the advisory (snakeyaml below 2.0 is vulnerable)
// and a Maven repository with jackson's POM and the versions of both.
func conflictServers(t *testing.T) (osv, repo *httptest.Server) {
	t.Helper()
	osv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/querybatch":
			var q struct {
				Queries []struct {
					Package struct{ Name string } `json:"package"`
				} `json:"queries"`
			}
			_ = json.NewDecoder(r.Body).Decode(&q)
			var results []any
			for _, query := range q.Queries {
				if query.Package.Name != "org.yaml:snakeyaml" {
					results = append(results, map[string]any{})
					continue
				}
				results = append(results, map[string]any{"vulns": []any{map[string]any{"id": "CVE-E2E-SNAKE", "modified": "2026-01-01T00:00:00Z"}}})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
		case "/v1/vulns/CVE-E2E-SNAKE":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": "CVE-E2E-SNAKE", "summary": "constructor deserialization", "modified": "2026-01-01T00:00:00Z",
				"database_specific": map[string]any{"severity": "HIGH"},
				"affected": []any{map[string]any{
					"package": map[string]any{"ecosystem": "Maven", "name": "org.yaml:snakeyaml"},
					"ranges":  []any{map[string]any{"type": "ECOSYSTEM", "events": []any{map[string]any{"introduced": "0"}, map[string]any{"fixed": "2.0"}}}},
				}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	files := map[string]string{
		"/com/fasterxml/jackson/dataformat/jackson-dataformat-yaml/maven-metadata.xml":                        `<metadata><versioning><versions><version>2.15.0</version></versions></versioning></metadata>`,
		"/com/fasterxml/jackson/dataformat/jackson-dataformat-yaml/2.15.0/jackson-dataformat-yaml-2.15.0.pom": jacksonPOM,
		"/org/yaml/snakeyaml/maven-metadata.xml":                                                              `<metadata><versioning><versions><version>1.33</version><version>2.0</version></versions></versioning></metadata>`,
		"/com/acme/yaml-tool/1.0/yaml-tool-1.0.pom":                                                           toolPOM,
	}
	repo = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	return osv, repo
}

// TestMajorVersionConflictEndToEnd: the only fix of a transitive snakeyaml
// is the next major, which jackson-dataformat-yaml does not ask for. The scan
// says so, deepward fix reports the target as manual, and with an ignore rule
// that allows the conflict the pin is proposed.
func TestMajorVersionConflictEndToEnd(t *testing.T) {
	mvn := buildFakeMvn(t)
	osv, repo := conflictServers(t)
	defer osv.Close()
	defer repo.Close()
	dir := t.TempDir()
	tree := filepath.Join(t.TempDir(), "tree.json")
	for path, content := range map[string]string{filepath.Join(dir, "pom.xml"): conflictPOM, tree: conflictTree} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := `tools:
  mvn:
    path: ` + filepath.ToSlash(mvn) + `
    env:
      FAKEMVN_TREE: ` + filepath.ToSlash(tree) + `
plugins:
  osv:
    apiUrl: ` + osv.URL + `
  maven:
    repositories:
      - {id: test, url: ` + repo.URL + `}
  outdated-dependencies:
    enabled: false
`
	write := func(extra string) {
		if err := os.WriteFile(filepath.Join(dir, "deepward.yaml"), []byte(cfg+extra), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("")
	scan := deepward(t, dir, nil, "scan", "--format", "json", "--cache-dir", t.TempDir())
	var report struct {
		Findings []struct {
			Analyzer   string         `json:"analyzer"`
			Properties map[string]any `json:"properties"`
		} `json:"findings"`
	}
	data, _ := os.ReadFile(filepath.Join(dir, "deepward-out", "deepward-report.json"))
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatalf("report: %v\n%s\n%s", err, scan.stdout, scan.stderr)
	}
	var conflicts any
	for _, f := range report.Findings {
		if f.Analyzer == "dependency-vulnerabilities" {
			conflicts = f.Properties["pinConflicts"]
		}
		if f.Analyzer == "major-version-conflicts" {
			t.Errorf("no conflict exists before the fix: %v", f.Properties)
		}
	}
	list, _ := conflicts.([]any)
	if len(list) != 1 || list[0].(map[string]any)["requested"] != "1.33" {
		t.Fatalf("pinConflicts: %v\n%s\n%s", conflicts, scan.stdout, scan.stderr)
	}

	fix := deepward(t, dir, nil, "fix", "--cache-dir", t.TempDir())
	want := "org.yaml:snakeyaml 2.0 is resolved, but com.fasterxml.jackson.dataformat:jackson-dataformat-yaml 2.15.0 asks for 1.33"
	if fix.code != 0 || !strings.Contains(fix.stdout, want) || strings.Contains(fix.stdout, "+      <dependency>") {
		t.Fatalf("fix: exit %d\n%s\n%s", fix.code, fix.stdout, fix.stderr)
	}

	write("ignore:\n  - id: major-version-conflict\n    purl: pkg:maven/org.yaml/snakeyaml\n    reason: jackson-dataformat-yaml 2.15 works with snakeyaml 2.x\n")
	allowed := deepward(t, dir, nil, "fix", "--cache-dir", t.TempDir())
	if allowed.code != 0 || !strings.Contains(allowed.stdout, "<artifactId>snakeyaml</artifactId>") || !strings.Contains(allowed.stdout, "<version>2.0</version>") ||
		strings.Contains(allowed.stdout, want) {
		t.Fatalf("fix with the conflict allowed: exit %d\n%s\n%s", allowed.code, allowed.stdout, allowed.stderr)
	}
}

// TestDecisionRequestEndToEnd: with fix.guarded.publish, the pin rejected by
// the guard is planned and published as a draft decision request; closed by
// a human, it is dismissed while the conflicts stay the same, and a new
// conflict opens a new one.
func TestDecisionRequestEndToEnd(t *testing.T) {
	mvn := buildFakeMvn(t)
	osv, repo := conflictServers(t)
	defer osv.Close()
	defer repo.Close()
	gitlab := &decisionGitLab{}
	gl := httptest.NewServer(gitlab)
	defer gl.Close()
	dir := t.TempDir()
	tree := filepath.Join(t.TempDir(), "tree.json")
	writeFile := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(filepath.Join(dir, "pom.xml"), conflictPOM)
	writeFile(tree, conflictTree)
	writeFile(filepath.Join(dir, "deepward.yaml"), `tools:
  mvn:
    path: `+filepath.ToSlash(mvn)+`
    env:
      FAKEMVN_TREE: `+filepath.ToSlash(tree)+`
plugins:
  osv:
    apiUrl: `+osv.URL+`
  maven:
    repositories:
      - {id: test, url: `+repo.URL+`}
  outdated-dependencies:
    enabled: false
fix:
  guarded:
    publish: true
`)
	env := map[string]string{
		"DEEPWARD_GITLAB_TOKEN": "glpat-e2e", "GITLAB_CI": "true", "CI_PROJECT_URL": "https://gitlab.example/team/billing",
		"CI_PROJECT_PATH": "team/billing", "CI_DEFAULT_BRANCH": "main", "CI_API_V4_URL": gl.URL + "/api/v4",
	}
	reason := "org.yaml:snakeyaml 2.0 is resolved, but com.fasterxml.jackson.dataformat:jackson-dataformat-yaml 2.15.0 asks for 1.33"
	dry := deepward(t, dir, env, "fix", "--cache-dir", t.TempDir())
	if dry.code != 0 || !strings.Contains(dry.stdout, "[needs decision]") || !strings.Contains(dry.stdout, "NEEDS DECISION: pkg:maven/org.yaml/snakeyaml: "+reason) ||
		!strings.Contains(dry.stdout, "<artifactId>snakeyaml</artifactId>") || !strings.Contains(dry.stdout, "1 needing a decision") {
		t.Fatalf("dry run: exit %d\n%s\n%s", dry.code, dry.stdout, dry.stderr)
	}
	run := deepward(t, dir, env, "fix", "--publish", "--cache-dir", t.TempDir())
	if run.code != 0 || len(gitlab.mrs) != 1 {
		t.Fatalf("publish: exit %d\n%s\n%s", run.code, run.stdout, run.stderr)
	}
	mr := gitlab.mrs[0]
	desc, _ := mr["description"].(string)
	if !strings.HasPrefix(mr["title"].(string), "Draft: Deepward: [needs decision] ") || !strings.Contains(desc, reason) ||
		!strings.Contains(desc, "purl: pkg:maven/org.yaml/snakeyaml") || !strings.Contains(strings.Join(toStrings(mr["labels"]), ","), "deepward-needs-decision") {
		t.Fatalf("decision request: %+v", mr)
	}
	gitlab.mu.Lock()
	mr["state"], mr["updated_at"] = "closed", "2026-12-01T00:00:00Z"
	gitlab.mu.Unlock()
	again := deepward(t, dir, env, "fix", "--publish", "--cache-dir", t.TempDir())
	if again.code != 0 || len(gitlab.mrs) != 1 || !strings.Contains(again.stdout, "dismissed (closed by a human, conflicts unchanged): https://gitlab.example/team/billing/-/merge_requests/1") {
		t.Fatalf("dismissed: exit %d\n%s\n%s", again.code, again.stdout, again.stderr)
	}
	// A second library now asks for snakeyaml 1.x: the conflicts changed.
	writeFile(tree, toolTree)
	changed := deepward(t, dir, env, "fix", "--publish", "--cache-dir", t.TempDir())
	if changed.code != 0 || len(gitlab.mrs) != 2 || !strings.Contains(changed.stdout, "created: ") {
		t.Fatalf("changed conflict: exit %d mrs=%d\n%s\n%s", changed.code, len(gitlab.mrs), changed.stdout, changed.stderr)
	}
}

func toStrings(v any) []string {
	var out []string
	switch x := v.(type) {
	case []string:
		out = x
	case []any:
		for _, s := range x {
			out = append(out, fmt.Sprint(s))
		}
	}
	return out
}
