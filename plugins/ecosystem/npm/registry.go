package npm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"

	"github.com/deepward-oss/deepward/pkg/sdk/deps"
)

// registry is a configured npm registry.
type registry struct {
	URL      string
	Scope    string
	Token    string
	Username string
	Password string
}

// registryClient lists versions through the npm registry protocol.
type registryClient struct {
	registries []registry
	http       *deps.HTTPGetter

	mu   sync.Mutex
	docs map[string]packumentResult
}

// forPackage selects the registry for a package: the one configured for its
// scope, otherwise the first unscoped registry.
func (c *registryClient) forPackage(name string) registry {
	scope := ""
	if strings.HasPrefix(name, "@") {
		scope, _, _ = strings.Cut(name, "/")
	}
	for _, r := range c.registries {
		if r.Scope != "" && r.Scope == scope {
			return r
		}
	}
	for _, r := range c.registries {
		if r.Scope == "" {
			return r
		}
	}
	return registry{URL: DefaultRegistry}
}

// packument is the part of a package's abbreviated registry metadata
// deepward reads.
type packument struct {
	Versions map[string]packumentVersion `json:"versions"`
}

type packumentVersion struct {
	Deprecated           json.RawMessage   `json:"deprecated"`
	Dependencies         map[string]string `json:"dependencies"`
	OptionalDependencies map[string]string `json:"optionalDependencies"`
}

type packumentResult struct {
	doc *packument
	err error
}

// packument fetches and parses the metadata of a package once per run.
func (c *registryClient) packument(ctx context.Context, name string) (*packument, error) {
	c.mu.Lock()
	if res, ok := c.docs[name]; ok {
		c.mu.Unlock()
		return res.doc, res.err
	}
	c.mu.Unlock()
	doc, err := c.fetch(ctx, name)
	if ctx.Err() != nil {
		return nil, err // do not memoize cancellations
	}
	c.mu.Lock()
	if c.docs == nil {
		c.docs = map[string]packumentResult{}
	}
	c.docs[name] = packumentResult{doc, err}
	c.mu.Unlock()
	return doc, err
}

func (c *registryClient) fetch(ctx context.Context, name string) (*packument, error) {
	r := c.forPackage(name)
	h := http.Header{}
	h.Set("Accept", "application/vnd.npm.install-v1+json; q=1.0, application/json; q=0.8")
	switch {
	case r.Token != "":
		h.Set("Authorization", "Bearer "+r.Token)
	case r.Username != "":
		h.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(r.Username+":"+r.Password)))
	}
	// Scoped names keep the "@" and encode the slash: @scope%2fname.
	u := r.URL + "/" + strings.ReplaceAll(url.PathEscape(name), "%40", "@")
	data, status, err := c.http.Get(ctx, u, h)
	switch {
	case err != nil:
		return nil, fmt.Errorf("npm registry %s: %w", r.URL, err)
	case status == http.StatusNotFound:
		return nil, deps.ErrPackageNotFound
	case status != http.StatusOK:
		return nil, fmt.Errorf("npm registry %s: HTTP %d for %s", r.URL, status, name)
	}
	var doc packument
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("npm registry %s: invalid metadata for %s: %w", r.URL, name, err)
	}
	if len(doc.Versions) == 0 {
		return nil, deps.ErrPackageNotFound
	}
	return &doc, nil
}

// Versions returns the published, non-deprecated versions of a package.
func (c *registryClient) Versions(ctx context.Context, name string) ([]string, error) {
	doc, err := c.packument(ctx, name)
	if err != nil {
		return nil, err
	}
	var out []string
	for v, meta := range doc.Versions {
		d := bytes.TrimSpace(meta.Deprecated)
		if len(d) > 0 && !bytes.Equal(d, []byte("false")) && !bytes.Equal(d, []byte(`""`)) {
			continue
		}
		out = append(out, v)
	}
	sort.Strings(out)
	return out, nil
}

// Dependencies returns the dependency ranges a published version declares,
// without the optional ones (npm lists them in both maps).
func (c *registryClient) Dependencies(ctx context.Context, name, version string) (map[string]string, error) {
	doc, err := c.packument(ctx, name)
	if err != nil {
		return nil, err
	}
	meta, ok := doc.Versions[version]
	if !ok {
		return nil, fmt.Errorf("%s@%s: %w", name, version, deps.ErrPackageNotFound)
	}
	out := map[string]string{}
	for dep, rng := range meta.Dependencies {
		if _, optional := meta.OptionalDependencies[dep]; !optional {
			out[dep] = rng
		}
	}
	return out, nil
}
