package depvuln

import (
	"context"
	"fmt"
	"strings"

	"github.com/deepward-oss/deepward/pkg/sdk"
	"github.com/deepward-oss/deepward/pkg/sdk/deps"
)

// pinConflict is a parent library that asks for another major version of a
// package than its fixed version.
type pinConflict struct {
	parent    deps.Node
	requested string
}

// pinConflicts compares the fixed version of a transitive package with what
// its parent libraries ask for. A parent whose request the current version
// already does not satisfy is left out: the pin does not change its line.
func pinConflicts(ctx context.Context, project sdk.Project, g *deps.Graph, registry deps.VersionRegistry, n deps.Node, fixed deps.Version) []pinConflict {
	var out []pinConflict
	for _, r := range deps.RequestedBy(ctx, project, g, registry, n.ID) {
		if r.Requested == "" {
			continue
		}
		same, known := deps.SameLine(n.Ecosystem, r.Requested, fixed.String())
		if !known || same {
			continue
		}
		if cur, known := deps.SameLine(n.Ecosystem, r.Requested, n.Version); known && !cur {
			continue
		}
		out = append(out, pinConflict{parent: r.Parent, requested: r.Requested})
	}
	return out
}

// conflictNote extends the recommendation when pinning the fixed version
// crosses a major under some libraries.
func conflictNote(n deps.Node, fixed deps.Version, up probe, conflicts []pinConflict) string {
	names := make([]string, 0, len(conflicts))
	for _, c := range conflicts {
		names = append(names, fmt.Sprintf("%s %s (asks for %s)", c.parent.Name, c.parent.Version, c.requested))
	}
	note := fmt.Sprintf("a pin to %s would move %s to another major version under %s, which may break at run time",
		fixed, n.Name, strings.Join(names, ", "))
	if up.ancestor.ID != "" {
		return note + fmt.Sprintf("; prefer upgrading %s instead of pinning", up.ancestor.Name)
	}
	return note + "; prefer upgrading the libraries that bring it instead of pinning"
}
