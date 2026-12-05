package deps

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"

	"github.com/deepward-oss/deepward/pkg/sdk"
)

// Request is what one parent package asks for a node: the version or range
// in the ecosystem's syntax, before conflict resolution.
type Request struct {
	Parent Node
	// Requested is empty when it is unknown: the edge does not record it and
	// the registry could not list the parent's dependencies.
	Requested string
	// FromRegistry is true when Requested comes from the registry (the
	// parent's published metadata, such as its POM), not from the edge.
	FromRegistry bool
	// Err tells why Requested is unknown, when a registry lookup failed.
	Err error
}

// requestMemo caches DependencyLister results per parent package of a
// graph, so that analyzers sharing a graph read each POM once.
type requestMemo struct {
	mu   sync.Mutex
	deps map[string]listed
}

type listed struct {
	deps map[string]string
	err  error
}

// RequestedBy returns, for each parent package of a node (not the root and
// not modules, whose edges are the project's own declarations), the version
// the parent asks for: from the edge when the ecosystem records it, else
// from registry's DependencyLister at the parent's resolved version. Lister
// results are memoized per graph. Requests are sorted by parent ID.
func RequestedBy(ctx context.Context, project sdk.Project, g *Graph, registry VersionRegistry, nodeID string) []Request {
	if g.index == nil {
		g.reindex()
	}
	lister, _ := registry.(DependencyLister)
	n, ok := g.Node(nodeID)
	if !ok {
		return nil
	}
	parents := append([]string(nil), g.parents[nodeID]...)
	sort.Strings(parents)
	var out []Request
	for _, from := range parents {
		if g.declares(from) {
			continue
		}
		parent, ok := g.Node(from)
		if !ok {
			continue
		}
		r := Request{Parent: parent, Requested: g.requested[[2]string{from, nodeID}]}
		if r.Requested == "" {
			r.Requested, r.Err = g.listedRequest(ctx, project, lister, parent, n.Name)
			r.FromRegistry = r.Requested != ""
		}
		out = append(out, r)
	}
	return out
}

// errNoLister is reported when an edge has no requested version and the
// registry cannot list dependencies.
var errNoLister = errors.New("the registry cannot list published dependencies")

func (g *Graph) listedRequest(ctx context.Context, project sdk.Project, lister DependencyLister, parent Node, name string) (string, error) {
	if lister == nil {
		return "", errNoLister
	}
	memo := g.memo
	if memo == nil {
		memo = &requestMemo{}
	}
	memo.mu.Lock()
	got, ok := memo.deps[parent.ID]
	memo.mu.Unlock()
	if !ok {
		p := parent.PURL()
		got.deps, got.err = lister.Dependencies(ctx, project, p.WithoutVersion().String(), parent.Version)
		if ctx.Err() == nil {
			memo.mu.Lock()
			if memo.deps == nil {
				memo.deps = map[string]listed{}
			}
			memo.deps[parent.ID] = got
			memo.mu.Unlock()
		}
	}
	if got.err != nil {
		return "", fmt.Errorf("dependencies of %s %s: %w", parent.Name, parent.Version, got.err)
	}
	v, ok := got.deps[name]
	if !ok || v == "" {
		return "", fmt.Errorf("%s %s does not declare a version of %s", parent.Name, parent.Version, name)
	}
	return v, nil
}
