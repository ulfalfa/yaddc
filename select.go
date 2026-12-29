package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var errNoDisplay = errors.New("no external DDC display found: check cable and that the monitor is awake")

// resolveDisplay picks a display by number (1-based), config alias, or a match on the model name.
// Without a selection the first display is used. A number that is no valid display number
// ("27", "40") is matched against the model name like any other text.
func resolveDisplay(displays []display, cfg config, selected string) (display, error) {
	if len(displays) == 0 {
		return display{}, errNoDisplay
	}
	if selected == "" {
		return displays[0], nil
	}
	if n, err := strconv.Atoi(selected); err == nil && n >= 1 && n <= len(displays) {
		return displays[n-1], nil
	}
	if model, ok := modelForAlias(cfg, selected); ok {
		return findByModel(displays, model, selected)
	}
	return findByModel(displays, selected, selected)
}

func modelForAlias(cfg config, alias string) (string, bool) {
	for model, dc := range cfg.Displays {
		if dc.Alias != "" && strings.EqualFold(dc.Alias, alias) {
			return strings.TrimSpace(model), true
		}
	}
	return "", false
}

// findByModel matches model against display names in tiers, the first tier with a hit wins:
// exact name, substring of the name without the vendor word ("DE" finds "DELL U2724DE" but not
// "DELL U4025QW"), substring of the full name.
func findByModel(displays []display, model, selected string) (display, error) {
	want := strings.ToLower(model)
	tiers := []func(name string) bool{
		func(name string) bool { return name == want },
		func(name string) bool { return strings.Contains(withoutVendor(name), want) },
		func(name string) bool { return strings.Contains(name, want) },
	}
	var candidates []display
	for _, match := range tiers {
		candidates = candidates[:0]
		for _, d := range displays {
			if d.named && match(strings.ToLower(d.name)) {
				candidates = append(candidates, d)
			}
		}
		if len(candidates) > 0 {
			break
		}
	}
	switch len(candidates) {
	case 1:
		return candidates[0], nil
	case 0:
		return display{}, fmt.Errorf("no connected display matches %q: check \"yaddc list\" (it may be off or unplugged)", selected)
	}
	numbers := make([]string, len(candidates))
	for i, d := range candidates {
		numbers[i] = strconv.Itoa(d.index)
	}
	return display{}, fmt.Errorf("%q matches %d displays (%s): use a longer match or a display number", selected, len(candidates), strings.Join(numbers, ", "))
}

// withoutVendor drops the first word of a model name ("dell u2724de" -> "u2724de").
func withoutVendor(name string) string {
	if _, rest, found := strings.Cut(name, " "); found {
		return rest
	}
	return name
}
