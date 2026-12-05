package e2e

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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
