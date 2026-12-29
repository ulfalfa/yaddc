package main

import (
	"reflect"
	"testing"
)

func testDisplays() []display {
	return []display{
		{index: 1, name: "DELL U2724DE", named: true},
		{index: 2, name: "DELL U4025QW", named: true},
		{index: 3, name: "(EDID unreadable)"},
	}
}

func TestResolveDisplay(t *testing.T) {
	cfg := config{Displays: map[string]displayConfig{"DELL U4025QW": {Alias: "desk"}, "DELL GONE": {Alias: "old"}}}
	cases := map[string]int{"1": 1, "2": 2, "U2724DE": 1, "dell u4025qw": 2, "desk": 2, "DESK": 2}
	for sel, want := range cases {
		d, err := resolveDisplay(testDisplays(), cfg, sel)
		if err != nil || d.index != want {
			t.Errorf("%s: got %v, %v; want %d", sel, d, err, want)
		}
	}
	for _, sel := range []string{"", "0", "4", "DELL", "nope", "old"} {
		if _, err := resolveDisplay(testDisplays(), cfg, sel); err == nil {
			t.Errorf("%q: want error", sel)
		}
	}
	if d, err := resolveDisplay(testDisplays()[:1], cfg, ""); err != nil || d.index != 1 {
		t.Errorf("single display without -d: %v, %v", d, err)
	}
	if _, err := resolveDisplay(nil, cfg, "1"); err == nil {
		t.Error("no displays: want error")
	}
}

func TestModelNames(t *testing.T) {
	got := modelNames(testDisplays())
	if !reflect.DeepEqual(got, []string{"DELL U2724DE", "DELL U4025QW"}) {
		t.Errorf("got %v", got)
	}
}
