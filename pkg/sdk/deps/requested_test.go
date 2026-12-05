package deps_test

import (
	"context"
	"strings"
	"testing"

	"github.com/deepward-oss/deepward/pkg/sdk"
	"github.com/deepward-oss/deepward/pkg/sdk/deps"
	"github.com/deepward-oss/deepward/pkg/sdk/deps/depstest"
)

const (
	root    = "project:app"
	jackson = "pkg:maven/com.fasterxml.jackson.dataformat/jackson-dataformat-yaml@2.15.0"
	other   = "pkg:maven/org.example/other@1.0"
	snake   = "pkg:maven/org.yaml/snakeyaml@2.0"
)

func requestGraph(t *testing.T, edges []deps.Edge) *deps.Graph {
	t.Helper()
	nodes := []deps.Node{
		{ID: deps.ModuleID("api"), Kind: deps.KindModule, Name: "api"},
		{ID: jackson, Ecosystem: deps.Maven, Name: "com.fasterxml.jackson.dataformat:jackson-dataformat-yaml", Version: "2.15.0"},
		{ID: other, Ecosystem: deps.Maven, Name: "org.example:other", Version: "1.0"},
		{ID: snake, Ecosystem: deps.Maven, Name: "org.yaml:snakeyaml", Version: "2.0"},
	}
	g, err := deps.NewGraph(root, "test", nodes, edges)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestRequestedByWithLister(t *testing.T) {
	g := requestGraph(t, []deps.Edge{
		{From: root, To: deps.ModuleID("api")},
		{From: deps.ModuleID("api"), To: jackson},
		{From: deps.ModuleID("api"), To: other},
		{From: deps.ModuleID("api"), To: snake, Requested: "2.0"},
		{From: jackson, To: snake},
		{From: other, To: snake, Requested: "[1.0,3.0)"},
	})
	reg := &depstest.ListingEcosystem{Deps: map[string]map[string]string{
		"pkg:maven/com.fasterxml.jackson.dataformat/jackson-dataformat-yaml@2.15.0": {"org.yaml:snakeyaml": "1.33"},
	}}
	ctx, p := context.Background(), sdk.Project{ID: "maven:."}
	for i := 0; i < 2; i++ {
		got := deps.RequestedBy(ctx, p, g, reg, snake)
		if len(got) != 2 {
			t.Fatalf("requests = %+v", got)
		}
		if got[0].Parent.ID != jackson || got[0].Requested != "1.33" || !got[0].FromRegistry || got[0].Err != nil {
			t.Errorf("jackson request = %+v", got[0])
		}
		if got[1].Parent.ID != other || got[1].Requested != "[1.0,3.0)" || got[1].FromRegistry {
			t.Errorf("other request = %+v", got[1])
		}
	}
	if reg.Calls.Load() != 1 {
		t.Errorf("lister calls = %d, want 1 (memoized)", reg.Calls.Load())
	}
	if got := deps.RequestedBy(ctx, p, g, reg, "pkg:maven/x/y@1"); got != nil {
		t.Errorf("unknown node = %+v", got)
	}
}

func TestRequestedByUnknown(t *testing.T) {
	edges := []deps.Edge{{From: root, To: jackson}, {From: jackson, To: snake}, {From: root, To: other}, {From: other, To: snake}}
	ctx, p := context.Background(), sdk.Project{ID: "maven:."}

	got := deps.RequestedBy(ctx, p, requestGraph(t, edges), &depstest.Ecosystem{}, snake)
	if len(got) != 2 || got[0].Requested != "" || got[0].Err == nil || !strings.Contains(got[0].Err.Error(), "cannot list") {
		t.Fatalf("without lister = %+v", got)
	}

	reg := &depstest.ListingEcosystem{Deps: map[string]map[string]string{
		"pkg:maven/org.example/other@1.0": {"org.yaml:snakeyaml": ""},
	}}
	got = deps.RequestedBy(ctx, p, requestGraph(t, edges), reg, snake)
	if got[0].Err == nil || !strings.Contains(got[0].Err.Error(), "package not found") {
		t.Errorf("missing POM = %+v", got[0])
	}
	if got[1].Err == nil || !strings.Contains(got[1].Err.Error(), "does not declare a version") {
		t.Errorf("no version = %+v", got[1])
	}

	// A graph decoded from JSON has no memo; lookups still work.
	var g deps.Graph
	g.Root, g.Nodes, g.Edges = root, requestGraph(t, edges).Nodes, edges
	if got := deps.RequestedBy(ctx, p, &g, reg, snake); len(got) != 2 {
		t.Errorf("decoded graph = %+v", got)
	}
}
