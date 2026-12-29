package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// displayConfig holds settings for one monitor model.
type displayConfig struct {
	Alias  string            `json:"alias"` // short name for -d, empty if unused
	Inputs map[string]uint16 `json:"inputs"`
}

type config struct {
	Inputs   map[string]uint16        `json:"inputs"`   // aliases for all displays
	Displays map[string]displayConfig `json:"displays"` // keyed by EDID model name, e.g. "DELL U4025QW"
}

// configPath returns $XDG_CONFIG_HOME/yaddc/config.json, or ~/.config/yaddc/config.json.
func configPath(xdgConfigHome, home string) (string, error) {
	switch {
	case xdgConfigHome != "":
		return filepath.Join(xdgConfigHome, "yaddc", "config.json"), nil
	case home != "":
		return filepath.Join(home, ".config", "yaddc", "config.json"), nil
	}
	return "", errors.New("cannot locate config: set HOME or XDG_CONFIG_HOME")
}

func defaultConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot locate home directory: %w", err)
	}
	return configPath(os.Getenv("XDG_CONFIG_HOME"), home)
}

// loadConfig reads the config; a missing file yields an empty config.
func loadConfig(path string) (config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return config{}, nil
	}
	if err != nil {
		return config{}, fmt.Errorf("cannot read %s: %w", path, err)
	}
	var c config
	if err := json.Unmarshal(data, &c); err != nil {
		return config{}, fmt.Errorf("invalid config %s: %w (fix the JSON or delete the file and run \"yaddc config init\")", path, err)
	}
	if err := validateInputs(c.Inputs); err != nil {
		return config{}, fmt.Errorf("invalid config %s: %w", path, err)
	}
	seen := map[string]string{}
	for model, dc := range c.Displays {
		if err := validateInputs(dc.Inputs); err != nil {
			return config{}, fmt.Errorf("invalid config %s, display %q: %w", path, model, err)
		}
		if dc.Alias == "" {
			continue
		}
		if err := validateName("display alias", dc.Alias); err != nil {
			return config{}, fmt.Errorf("invalid config %s, display %q: %w", path, model, err)
		}
		if other, dup := seen[dc.Alias]; dup {
			return config{}, fmt.Errorf("invalid config %s: display alias %q is used by both %q and %q", path, dc.Alias, other, model)
		}
		seen[dc.Alias] = model
	}
	return c, nil
}

func validateInputs(inputs map[string]uint16) error {
	for name, v := range inputs {
		if err := validateAlias(name, v); err != nil {
			return err
		}
	}
	return nil
}

func validateName(kind, name string) error {
	if name == "" || name != strings.ToLower(name) || strings.ContainsAny(name, " \t") {
		return fmt.Errorf("%s %q must be lowercase without spaces", kind, name)
	}
	if _, err := strconv.ParseUint(name, 0, 16); err == nil {
		return fmt.Errorf("%s %q must not be a number", kind, name)
	}
	return nil
}

func validateAlias(name string, value uint16) error {
	if err := validateName("alias", name); err != nil {
		return err
	}
	if name == "list" {
		return fmt.Errorf("alias %q is reserved for \"yaddc input list\": pick another name", name)
	}
	if value > 0xFF {
		return fmt.Errorf("alias %q: input value %d out of range 0-255", name, value)
	}
	return nil
}

// defaultConfig is the template for "config init": built-in aliases plus an empty entry per model.
func defaultConfig(models []string) config {
	displays := make(map[string]displayConfig, len(models))
	for _, m := range models {
		displays[m] = displayConfig{Inputs: map[string]uint16{}}
	}
	return config{
		Inputs:   builtinInputs,
		Displays: displays,
	}
}

// writeDefaultConfig creates the config template; it never overwrites an existing file.
func writeDefaultConfig(path string, models []string) error {
	data, err := json.MarshalIndent(defaultConfig(models), "", "  ")
	if err != nil {
		return fmt.Errorf("cannot encode default config: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("cannot create %s: %w", filepath.Dir(path), err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s already exists: edit it directly or delete it first", path)
	}
	if err != nil {
		return fmt.Errorf("cannot create %s: %w", path, err)
	}
	defer f.Close()
	if _, err := f.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("cannot write %s: %w", path, err)
	}
	return nil
}

// mergeAliases overlays config aliases on the built-in ones.
func mergeAliases(builtin, configured map[string]uint16) map[string]uint16 {
	merged := make(map[string]uint16, len(builtin)+len(configured))
	for k, v := range builtin {
		merged[k] = v
	}
	for k, v := range configured {
		merged[k] = v
	}
	return merged
}

// aliasNames returns all aliases for value, sorted.
func aliasNames(aliases map[string]uint16, value uint16) []string {
	var names []string
	for name, v := range aliases {
		if v == value {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// aliasesFor resolves aliases for a monitor: built-in < global config < model config.
// The model name is matched case-insensitively against the EDID name.
func aliasesFor(c config, model string) map[string]uint16 {
	aliases := mergeAliases(builtinInputs, c.Inputs)
	for name, dc := range c.Displays {
		if strings.EqualFold(strings.TrimSpace(name), model) {
			aliases = mergeAliases(aliases, dc.Inputs)
		}
	}
	return aliases
}

// syncConfig adds an empty entry for every model missing from the config at path and returns the added models.
// Existing entries and settings stay untouched; the file is replaced atomically.
func syncConfig(path string, models []string) ([]string, error) {
	cfg, err := loadConfig(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("cannot stat %s: %w", path, err)
	}
	if cfg.Displays == nil {
		cfg.Displays = map[string]displayConfig{}
	}
	var added []string
	for _, model := range models {
		if hasModel(cfg, model) {
			continue
		}
		cfg.Displays[model] = displayConfig{Inputs: map[string]uint16{}}
		added = append(added, model)
	}
	if len(added) == 0 {
		return nil, nil
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("cannot encode config: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), info.Mode().Perm()); err != nil {
		return nil, fmt.Errorf("cannot write %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return nil, fmt.Errorf("cannot replace %s: %w (leftover %s can be deleted)", path, err, tmp)
	}
	return added, nil
}

func hasModel(c config, model string) bool {
	for name := range c.Displays {
		if strings.EqualFold(strings.TrimSpace(name), model) {
			return true
		}
	}
	return false
}
