package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestConfigPath(t *testing.T) {
	if p, _ := configPath("/x", "/h"); p != "/x/yaddc/config.json" {
		t.Errorf("xdg: %s", p)
	}
	if p, _ := configPath("", "/h"); p != "/h/.config/yaddc/config.json" {
		t.Errorf("home: %s", p)
	}
	if _, err := configPath("", ""); err == nil {
		t.Error("want error")
	}
}

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	if c, err := loadConfig(filepath.Join(dir, "missing.json")); err != nil || c.Inputs != nil {
		t.Errorf("missing file: %v, %v", c, err)
	}
	write := func(s string) string {
		p := filepath.Join(dir, "c.json")
		os.WriteFile(p, []byte(s), 0o644)
		return p
	}
	if c, err := loadConfig(write(`{"inputs":{"mac":15,"pc":25}}`)); err != nil || c.Inputs["pc"] != 25 {
		t.Errorf("valid: %v, %v", c, err)
	}
	for _, bad := range []string{`{`, `{"inputs":{"Mac":1}}`, `{"inputs":{"15":1}}`, `{"inputs":{"a":300}}`} {
		if _, err := loadConfig(write(bad)); err == nil {
			t.Errorf("%s: want error", bad)
		}
	}
}

func TestWriteDefaultConfigNoOverwrite(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "config.json")
	if err := writeDefaultConfig(p, []string{"DELL A", "DELL B"}); err != nil {
		t.Fatal(err)
	}
	c, err := loadConfig(p)
	if err != nil || !reflect.DeepEqual(c.Inputs, builtinInputs) {
		t.Fatalf("roundtrip: %v, %v", c, err)
	}
	if _, ok := c.Displays["DELL A"]; !ok || len(c.Displays) != 2 {
		t.Fatalf("displays: %v", c.Displays)
	}
	if err := writeDefaultConfig(p, []string{"DELL A", "DELL B"}); err == nil {
		t.Error("second write: want error")
	}
}

func TestMergeAndNames(t *testing.T) {
	m := mergeAliases(map[string]uint16{"dp1": 15}, map[string]uint16{"mac": 15, "dp1": 99})
	if m["dp1"] != 99 {
		t.Error("config must override builtin")
	}
	if got := aliasNames(m, 15); !reflect.DeepEqual(got, []string{"mac"}) {
		t.Errorf("got %v", got)
	}
}

func TestAliasesForModel(t *testing.T) {
	c := config{
		Inputs: map[string]uint16{"mac": 15},
		Displays: map[string]displayConfig{
			"dell u4025qw": {Inputs: map[string]uint16{"pc": 25, "mac": 16}},
		},
	}
	got := aliasesFor(c, "DELL U4025QW")
	if got["pc"] != 25 || got["mac"] != 16 || got["dp1"] != 0x0F {
		t.Errorf("matching model: %v", got)
	}
	other := aliasesFor(c, "DELL U2724DE")
	if _, ok := other["pc"]; ok || other["mac"] != 15 {
		t.Errorf("other model: %v", other)
	}
}

func TestLoadConfigInvalidDisplayAlias(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	os.WriteFile(p, []byte(`{"displays":{"X":{"inputs":{"Bad":1}}}}`), 0o644)
	if _, err := loadConfig(p); err == nil {
		t.Error("want error")
	}
}

func TestLoadConfigDisplayAlias(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	write := func(s string) { os.WriteFile(p, []byte(s), 0o644) }
	write(`{"displays":{"A":{"alias":"desk"},"B":{"alias":"left"},"C":{}}}`)
	if _, err := loadConfig(p); err != nil {
		t.Errorf("valid: %v", err)
	}
	for _, bad := range []string{
		`{"displays":{"A":{"alias":"desk"},"B":{"alias":"desk"}}}`,
		`{"displays":{"A":{"alias":"Desk"}}}`,
		`{"displays":{"A":{"alias":"2"}}}`,
	} {
		write(bad)
		if _, err := loadConfig(p); err == nil {
			t.Errorf("%s: want error", bad)
		}
	}
}

func TestSyncConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.json")
	os.WriteFile(p, []byte(`{"inputs":{"mac":15},"displays":{"dell a":{"alias":"desk","inputs":{"pc":25}}}}`), 0o600)
	added, err := syncConfig(p, []string{"DELL A", "DELL B"})
	if err != nil || !reflect.DeepEqual(added, []string{"DELL B"}) {
		t.Fatalf("added %v, %v", added, err)
	}
	c, err := loadConfig(p)
	if err != nil || c.Displays["dell a"].Alias != "desk" || c.Displays["dell a"].Inputs["pc"] != 25 || c.Inputs["mac"] != 15 {
		t.Fatalf("existing settings changed: %+v, %v", c, err)
	}
	if _, ok := c.Displays["DELL B"]; !ok || len(c.Displays) != 2 {
		t.Fatalf("displays: %v", c.Displays)
	}
	if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
		t.Errorf("mode changed: %v", info.Mode())
	}
	if added, err := syncConfig(p, []string{"DELL A", "DELL B"}); err != nil || added != nil {
		t.Errorf("second sync: %v, %v", added, err)
	}
}

func TestValidateAliasReservedList(t *testing.T) {
	if err := validateAlias("list", 25); err == nil {
		t.Error("alias \"list\" is the input list subcommand: want error")
	}
}
