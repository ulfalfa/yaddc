package main

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func fakeGet(readings map[byte]vcpReading) vcpGetter {
	return func(code byte) (vcpReading, error) {
		r, ok := readings[code]
		if !ok {
			return vcpReading{}, errors.New("no reply")
		}
		return r, nil
	}
}

func TestCollectStatus(t *testing.T) {
	d := display{index: 1, name: "DELL U4025QW", serial: "ABC"}
	get := fakeGet(map[byte]vcpReading{
		vcpInput:      {Current: 0x1919},
		vcpBrightness: {Current: 35, Max: 100},
		vcpPower:      {Current: 1},
	})
	st := collectStatus(d, get, map[string]uint16{"tb": 25}, "desk")

	if want := (&inputStatus{Value: 25, Aliases: []string{"tb"}}); !reflect.DeepEqual(st.Input, want) {
		t.Errorf("input = %+v, want %+v", st.Input, want)
	}
	if st.Brightness == nil || st.Brightness.Current != 35 || st.Brightness.Max != 100 {
		t.Errorf("brightness = %+v", st.Brightness)
	}
	if st.Power == nil || st.Power.State != "on" {
		t.Errorf("power = %+v", st.Power)
	}
	if st.Volume != nil || st.Errors["volume"] != "no reply" {
		t.Errorf("volume should be nil with error, got %+v / %v", st.Volume, st.Errors)
	}
}

func TestFormatStatus(t *testing.T) {
	st := displayStatus{
		Index: 1, Model: "DELL U4025QW", Alias: "desk",
		Input:      &inputStatus{Value: 25, Aliases: []string{"tb"}},
		Brightness: &levelStatus{Current: 35, Max: 100},
		Power:      &powerStatus{Value: 1, State: "on"},
		Errors:     map[string]string{"volume": "no reply"},
	}
	out := formatStatus(st)
	for _, want := range []string{
		"Display 1: DELL U4025QW (desk)",
		"input:      25 (tb)",
		"brightness: 35/100",
		"volume:     n/a (no reply)",
		"power:      on",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestDisplayAlias(t *testing.T) {
	cfg := config{Displays: map[string]displayConfig{"DELL U4025QW": {Alias: "desk"}}}
	if got := displayAlias(cfg, "dell u4025qw"); got != "desk" {
		t.Errorf("alias = %q, want desk", got)
	}
	if got := displayAlias(cfg, "OTHER"); got != "" {
		t.Errorf("alias = %q, want empty", got)
	}
}
