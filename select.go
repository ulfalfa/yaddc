package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var errNoDisplay = errors.New("no external DDC display found: check cable and that the monitor is awake")

// resolveDisplay picks a display by number (1-based), config alias, or model name.
// Model names match case-insensitively, exactly or as a unique substring ("U2724DE").
func resolveDisplay(displays []display, cfg config, selected string) (display, error) {
	if len(displays) == 0 {
		return display{}, errNoDisplay
	}
	if selected == "" {
		if len(displays) == 1 {
			return displays[0], nil
		}
		return display{}, fmt.Errorf("%d displays found: pick one with -d (number, model name or alias; see \"yaddc list\")", len(displays))
	}
	if n, err := strconv.Atoi(selected); err == nil {
		if n < 1 || n > len(displays) {
			return display{}, fmt.Errorf("display %d does not exist: use a number from 1 to %d", n, len(displays))
		}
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

func findByModel(displays []display, model, selected string) (display, error) {
	var exact, partial []display
	for _, d := range displays {
		if !d.named {
			continue
		}
		switch {
		case strings.EqualFold(d.name, model):
			exact = append(exact, d)
		case strings.Contains(strings.ToLower(d.name), strings.ToLower(model)):
			partial = append(partial, d)
		}
	}
	candidates := exact
	if len(candidates) == 0 {
		candidates = partial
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
	return display{}, fmt.Errorf("%q matches %d displays (%s): use a display number instead", selected, len(candidates), strings.Join(numbers, ", "))
}
