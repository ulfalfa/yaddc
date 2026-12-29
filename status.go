package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// vcpGetter reads one VCP feature; display.getVCP satisfies it.
type vcpGetter func(code byte) (vcpReading, error)

type inputStatus struct {
	Value   uint16   `json:"value"`
	Aliases []string `json:"aliases"`
}

type levelStatus struct {
	Current uint16 `json:"current"`
	Max     uint16 `json:"max"`
}

type powerStatus struct {
	Value uint16 `json:"value"`
	State string `json:"state"`
}

// displayStatus is one monitor with all readable values. A value that could
// not be read is nil and its reason is in Errors under the same key.
type displayStatus struct {
	Index      int               `json:"index"`
	Model      string            `json:"model"`
	Alias      string            `json:"alias,omitempty"`
	Serial     string            `json:"serial,omitempty"`
	Input      *inputStatus      `json:"input"`
	Brightness *levelStatus      `json:"brightness"`
	Volume     *levelStatus      `json:"volume"`
	Power      *powerStatus      `json:"power"`
	Errors     map[string]string `json:"errors,omitempty"`
}

var powerStates = map[uint16]string{
	0x01: "on",
	0x02: "dpms-standby",
	0x03: "dpms-suspend",
	0x04: "standby",
	0x05: "off",
}

// displayAlias returns the configured alias for a model, empty if none.
func displayAlias(cfg config, model string) string {
	for name, dc := range cfg.Displays {
		if strings.EqualFold(strings.TrimSpace(name), model) {
			return dc.Alias
		}
	}
	return ""
}

// collectStatus reads all values of one display; read failures are recorded per value, not fatal.
func collectStatus(d display, get vcpGetter, aliases map[string]uint16, alias string) displayStatus {
	st := displayStatus{Index: d.index, Model: d.name, Alias: alias, Serial: d.serial, Errors: map[string]string{}}
	read := func(key string, code byte) (vcpReading, bool) {
		r, err := get(code)
		if err != nil {
			st.Errors[key] = err.Error()
			return vcpReading{}, false
		}
		return r, true
	}
	if r, ok := read("input", vcpInput); ok {
		// Non-continuous VCP: only the low byte is defined (see cmdInputGet).
		v := r.Current & 0xFF
		st.Input = &inputStatus{Value: v, Aliases: aliasNames(aliases, v)}
	}
	if r, ok := read("brightness", vcpBrightness); ok {
		st.Brightness = &levelStatus{Current: r.Current, Max: r.Max}
	}
	if r, ok := read("volume", vcpVolume); ok {
		st.Volume = &levelStatus{Current: r.Current, Max: r.Max}
	}
	if r, ok := read("power", vcpPower); ok {
		v := r.Current & 0xFF
		state, known := powerStates[v]
		if !known {
			state = "unknown"
		}
		st.Power = &powerStatus{Value: v, State: state}
	}
	if len(st.Errors) == 0 {
		st.Errors = nil
	}
	return st
}

// formatStatus renders one display as an indented block, like "hyprctl monitors".
func formatStatus(st displayStatus) string {
	var b strings.Builder
	header := fmt.Sprintf("Display %d: %s", st.Index, st.Model)
	if st.Alias != "" {
		header += fmt.Sprintf(" (%s)", st.Alias)
	}
	b.WriteString(header + "\n")
	line := func(key, value string) { fmt.Fprintf(&b, "\t%-11s %s\n", key+":", value) }
	missing := func(key string) string { return "n/a (" + st.Errors[key] + ")" }

	if st.Serial != "" {
		line("serial", st.Serial)
	}
	switch {
	case st.Input == nil:
		line("input", missing("input"))
	case len(st.Input.Aliases) > 0:
		line("input", fmt.Sprintf("%d (%s)", st.Input.Value, strings.Join(st.Input.Aliases, ", ")))
	default:
		line("input", fmt.Sprint(st.Input.Value))
	}
	for _, l := range []struct {
		key string
		val *levelStatus
	}{{"brightness", st.Brightness}, {"volume", st.Volume}} {
		if l.val == nil {
			line(l.key, missing(l.key))
		} else {
			line(l.key, fmt.Sprintf("%d/%d", l.val.Current, l.val.Max))
		}
	}
	if st.Power == nil {
		line("power", missing("power"))
	} else {
		line("power", st.Power.State)
	}
	return b.String()
}

// cmdStatus prints all values of all connected displays; with asJSON as a JSON array.
func cmdStatus(displays []display, cfg config, asJSON bool) error {
	if len(displays) == 0 {
		return errNoDisplay
	}
	statuses := make([]displayStatus, len(displays))
	for i, d := range displays {
		statuses[i] = collectStatus(d, d.getVCP, aliasesFor(cfg, d.name), displayAlias(cfg, d.name))
	}
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(statuses)
	}
	for i, st := range statuses {
		if i > 0 {
			fmt.Println()
		}
		fmt.Print(formatStatus(st))
	}
	return nil
}
