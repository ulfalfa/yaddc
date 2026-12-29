package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"
)

const usage = `usage: yaddc [-d DISPLAY] <command>
       yaddc --version

commands:
  list                 list DDC displays
  status [--json]      show all values of all displays (input, brightness, volume, power)
  input get            show current input
  input list           show input aliases per display (built-in + config)
  input set <input>    switch input (alias or VCP number, e.g. 25)
  config init          create config with an entry per connected display; if it exists, add missing displays
  config path          print config file location
  brightness get|set N set/show brightness (0..max, usually 0-100)
  volume get|set N     set/show speaker volume
  off                  put display into standby
  off hard             hard off (monitor may need its power button to wake)
  on                   wake display

-d selects a display by number (1-based, see "list"), a part of the model name
(e.g. 27, QW, U40, DE) or config alias. Without -d the first display is used.
Prefer a name match or alias: numbers shift when a monitor drops off the bus.`

// version is set at release build time via -ldflags "-X main.version=...".
var version = "dev"

var errUsage = errors.New(usage)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "yaddc:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("yaddc", flag.ContinueOnError)
	fs.Usage = func() {}
	selected := fs.String("d", "", "display number, model name or alias")
	showVersion := fs.Bool("version", false, "print version")
	if err := fs.Parse(args); err != nil {
		return errUsage
	}
	if *showVersion {
		fmt.Println(version)
		return nil
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return errUsage
	}
	if rest[0] == "config" {
		return cmdConfig(rest[1:])
	}
	cfg, err := loadConfigFile()
	if err != nil {
		return err
	}
	buses, err := openBuses()
	if err != nil {
		return err
	}
	defer closeBuses(buses)
	displays := discoverDisplays(buses)
	if rest[0] == "list" {
		return cmdList(displays)
	}
	if rest[0] == "status" && (len(rest) == 1 || len(rest) == 2 && rest[1] == "--json") {
		return cmdStatus(displays, cfg, len(rest) == 2)
	}
	if len(rest) == 2 && rest[0] == "input" && rest[1] == "list" {
		return cmdInputList(displays, cfg, *selected)
	}
	d, err := resolveDisplay(displays, cfg, *selected)
	if err != nil {
		return err
	}
	switch {
	case rest[0] == "off":
		mode, err := parseOffMode(rest[1:])
		if err != nil {
			return err
		}
		return d.setVCP(vcpPower, mode)
	case len(rest) == 1 && rest[0] == "on":
		return d.setVCP(vcpPower, powerOn)
	case len(rest) == 2 && isLevelControl(rest[0]) && rest[1] == "get":
		return cmdLevelGet(d, levelControls[rest[0]])
	case len(rest) == 3 && isLevelControl(rest[0]) && rest[1] == "set":
		return cmdLevelSet(d, levelControls[rest[0]], rest[2])
	case len(rest) == 2 && rest[0] == "input" && rest[1] == "get":
		return cmdInputGet(d, aliasesFor(cfg, d.name))
	case len(rest) == 3 && rest[0] == "input" && rest[1] == "set":
		return cmdInputSet(d, rest[2], aliasesFor(cfg, d.name))
	}
	return errUsage
}

func cmdList(displays []display) error {
	for _, d := range displays {
		fmt.Printf("[%d] %s\n", d.index, d.name)
	}
	return nil
}

func cmdInputGet(d display, aliases map[string]uint16) error {
	r, err := d.getVCP(vcpInput)
	if err != nil {
		return err
	}
	// Input source is a non-continuous VCP: only the low byte (SL) is defined.
	// Dell monitors repeat it in the high byte (0x1919 for input 25).
	value := r.Current & 0xFF
	if names := aliasNames(aliases, value); len(names) > 0 {
		fmt.Printf("%d (%s)\n", value, strings.Join(names, ", "))
		return nil
	}
	fmt.Println(value)
	return nil
}

func cmdInputSet(d display, input string, aliases map[string]uint16) error {
	v, err := parseInput(input, aliases)
	if err != nil {
		return err
	}
	return d.setVCP(vcpInput, v)
}

func isLevelControl(name string) bool {
	_, ok := levelControls[name]
	return ok
}

func cmdLevelGet(d display, code byte) error {
	r, err := d.getVCP(code)
	if err != nil {
		return err
	}
	fmt.Printf("%d (max %d)\n", r.Current, r.Max)
	return nil
}

func cmdLevelSet(d display, code byte, level string) error {
	r, err := d.getVCP(code) // max differs per monitor
	if err != nil {
		return err
	}
	v, err := parseLevel(level, r.Max)
	if err != nil {
		return err
	}
	return d.setVCP(code, v)
}

func loadConfigFile() (config, error) {
	path, err := defaultConfigPath()
	if err != nil {
		return config{}, err
	}
	return loadConfig(path)
}

func cmdInputList(displays []display, cfg config, selected string) error {
	shown := displays
	if selected != "" {
		d, err := resolveDisplay(displays, cfg, selected)
		if err != nil {
			return err
		}
		shown = []display{d}
	}
	if len(shown) == 0 {
		return errNoDisplay
	}
	for _, d := range shown {
		fmt.Printf("[%d] %s\n", d.index, d.name)
		printAliases(aliasesFor(cfg, d.name))
	}
	return nil
}

func printAliases(aliases map[string]uint16) {
	names := make([]string, 0, len(aliases))
	for name := range aliases {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		if aliases[names[i]] != aliases[names[j]] {
			return aliases[names[i]] < aliases[names[j]]
		}
		return names[i] < names[j]
	})
	for _, name := range names {
		fmt.Printf("  %-12s %d\n", name, aliases[name])
	}
}

func cmdConfig(args []string) error {
	path, err := defaultConfigPath()
	if err != nil {
		return err
	}
	switch {
	case len(args) == 1 && args[0] == "path":
		fmt.Println(path)
		return nil
	case len(args) == 1 && args[0] == "init":
		buses, err := openBuses()
		if err != nil {
			return err
		}
		defer closeBuses(buses)
		models := modelNames(discoverDisplays(buses))
		_, statErr := os.Stat(path)
		switch {
		case errors.Is(statErr, fs.ErrNotExist):
			if err := writeDefaultConfig(path, models); err != nil {
				return err
			}
			fmt.Println("created", path)
		case statErr != nil:
			return fmt.Errorf("cannot access %s: %w", path, statErr)
		default:
			added, err := syncConfig(path, models)
			if err != nil {
				return err
			}
			if len(added) == 0 {
				fmt.Println(path, "is up to date")
			} else {
				fmt.Printf("added to %s: %s\n", path, strings.Join(added, ", "))
			}
		}
		return nil
	}
	return errUsage
}

// modelNames returns the readable model names of displays (duplicates collapse in the config map).
func modelNames(displays []display) []string {
	var models []string
	for _, d := range displays {
		if d.named {
			models = append(models, d.name)
		}
	}
	return models
}
