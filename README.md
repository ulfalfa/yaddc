# yaddc

Yet another DDC tool. Control DDC/CI monitors from the macOS command line (Apple Silicon): switch inputs, set brightness and volume, power off, and show the state of all monitors.

Uses the private `IOAVService` API through cgo (same approach as m1ddc). Intel Macs are not supported.

## Install

```
curl -fsSL https://raw.githubusercontent.com/ulfalfa/yaddc/main/install.sh | sh
```

Installs the latest release to `~/.local/bin` after verifying its checksum. Set `INSTALL_DIR` (e.g. `/opt/homebrew/bin`) to change the target and `YADDC_VERSION` (e.g. `v0.1.0`) to pin a version. Or download the tarball from the Releases page, or build from source:

```
go build -o yaddc .
go test ./...
```

Requires Go and the Xcode command line tools (cgo). CI runs vet, gofmt, tests and build on every push and pull request.

## Releases

Versions follow [Semantic Versioning](https://semver.org) and are derived by [git-cliff](https://git-cliff.org) from [Conventional Commits](https://www.conventionalcommits.org) (`feat:` bumps minor, `fix:` bumps patch). To release, run the **release** workflow on `main` (Actions tab, or `gh workflow run release.yml`). It computes the next version, runs the tests, builds the binary, commits the updated `CHANGELOG.md` directly to `main`, tags that commit and publishes a GitHub release with notes. It fails if there is nothing to release. Preview locally with `git cliff --bumped-version`. `yaddc --version` prints the release version (`dev` for local builds).

## Usage

```
yaddc [-d DISPLAY] <command>

list                  list DDC displays
status [--json]       all values of all displays (input, brightness, volume, power)
input list            show input aliases per display
input get             show current input
input set <input>     switch input (alias or VCP number, e.g. 25)
brightness [N]        show brightness, or set it to N (0..max)
volume [N]            show speaker volume, or set it to N (0..max)
off                   standby (VCP 0xD6 = 4)
off hard              hard off (VCP 0xD6 = 5)
on                    wake display
config init           create config, or add missing displays to an existing one
config path           print config path
```

`-d` takes a display number (1-based, see `list`), a part of the model name (case-insensitive, e.g. `27`, `40`, `QW`, `DE`, `U40`) or a config alias. Numbers that are not a valid display number are matched against the name. The vendor word (`DELL`) is only matched if nothing else fits. An ambiguous match is an error. Without `-d` the first display is used. Prefer a name match or alias: numbers shift when a monitor drops off the bus.

## Config

`$XDG_CONFIG_HOME/yaddc/config.json`, or `~/.config/yaddc/config.json`. `yaddc config init` creates it (mode 0600) and, if it already exists, adds an empty entry for each connected display without touching anything else.

```json
{
  "inputs": { "dp1": 15, "dp2": 16, "hdmi1": 17, "hdmi2": 18 },
  "displays": {
    "DELL U4025QW": { "alias": "desk", "inputs": { "tb": 25 } }
  }
}
```

- Input aliases resolve in this order: built-in, global `inputs`, per-model `inputs`. Models match the EDID name case-insensitively.
- Aliases are lowercase, contain no spaces and are not numbers. Display aliases must be unique.
- Input values are VCP 0x60 values and differ per monitor model (Dell U4025QW: 15 = DP, 25 = Thunderbolt/USB-C, found empirically).

## Status

`yaddc status` prints every connected display with all readable values, similar to `hyprctl monitors`; `--json` emits an array for scripts. A value the monitor does not answer shows as `n/a (reason)`.

```
Display 1: DELL U4025QW (desk)
	input:      25 (tb)
	brightness: 35/100
	volume:     19/100
	power:      on
```

## Caveats

- After `off hard` many monitors stop answering DDC and need their power button; they then disappear from `yaddc list`.
- Dell monitors repeat the input value in the high byte (0x1919 for 25); yaddc uses the low byte.
- DDC replies need ~50 ms; reads and writes are retried up to 3 times.

## License

MIT, see [LICENSE](LICENSE).
