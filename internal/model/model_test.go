package model

import (
	"strings"
	"testing"
)

func TestBuildDedupesLinks(t *testing.T) {
	g, err := Build([]*Device{
		{Name: "a", ConnectsTo: []string{"b"}},
		{Name: "b", ConnectsTo: []string{"a"}},
		{Name: "vm", Host: "b"},
	})
	if err != nil {
		t.Fatal(err)
	}
	links, hosted := 0, 0
	for _, e := range g.Edges {
		if e.Kind == Link {
			links++
		} else {
			hosted++
		}
	}
	if links != 1 || hosted != 1 {
		t.Errorf("links=%d hosted=%d, want 1 and 1", links, hosted)
	}
	if g.Device("vm") == nil {
		t.Error("Device(vm) = nil")
	}
}

func TestBuildErrors(t *testing.T) {
	_, err := Build([]*Device{
		{Name: "a", Path: "a.md", ConnectsTo: []string{"ghost", "a"}},
		{Name: "a", Path: "other/a.md"},
	})
	if err == nil {
		t.Fatal("want error")
	}
	for _, want := range []string{"used twice", `"ghost"`, "itself"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q is missing %q", err, want)
		}
	}
}
