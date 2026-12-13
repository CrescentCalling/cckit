# cckit

cckit turns an empty folder into a working Roblox game project: Rojo sync, pinned tools, format, lint, type check and test scripts, CI, git hooks and docs for coding agents. It also checks your machine and project for the usual setup problems.

## Install

Pick one:

- **Download:** get the zip for your system from the [Releases](https://github.com/CrescentCalling/cckit/releases) page, unzip it, and put `cckit` (or `cckit.exe`) somewhere on your PATH. No GitHub account needed. The binaries are not signed: on macOS, if the system blocks a downloaded `cckit`, run `xattr -d com.apple.quarantine cckit` once. `checksums.txt` on the release lists the SHA-256 of every zip.
- **Rokit:** `rokit add --global CrescentCalling/cckit`. Rokit asks you to trust a new tool the first time; an agent or script that cannot answer the prompt runs `rokit trust CrescentCalling/cckit` first.

## Use

```sh
mkdir my-game && cd my-game
cckit init .
```

cckit asks for the game name and, optionally, the Roblox group or user, place and universe IDs. It writes the project, makes the first commit on `main`, installs the pinned tools with Rokit and runs the checks. Then it lists the few steps only you can do in Studio and on GitHub.

```sh
cckit doctor
```

Checks Rokit, the pinned tool versions, the Rojo Studio plugin, git hooks, your branch, leftover Aftman files and the Roblox Studio MCP server, with a one-line fix for each problem. Add `--json` for agents.

## Updating

```sh
rokit update --global cckit
cckit version
```

If `cckit` (or any Rokit tool) stops running after `rokit update`, run `rokit install` to download the version `rokit update` recorded. This is a known Rokit bug ([rojo-rbx/rokit#115](https://github.com/rojo-rbx/rokit/issues/115)). Projects you already made are not changed by an update; only new `cckit init` runs use the new template.

---

## What the generated project contains

| Path | What it is |
| --- | --- |
| `rokit.toml` | Pinned Rojo, Selene, StyLua, Lune and luau-lsp |
| `default.project.json` | Rojo project: `src/shared`, `src/server`, `src/client`, plus a baseplate and spawn |
| `src/` | A server and a client entry script, and `GameInfo`, an example pure module |
| `tests/` | A small Lune test runner and a spec for `GameInfo` |
| `scripts/check.sh` | Format, lint, Rojo build, type check (with checksum-pinned Roblox types) and tests |
| `.luaurc`, `stylua.toml`, `selene.toml`, `roblox.yml` | Strict Luau, formatting, lint rules and a pinned Roblox standard library for Selene |
| `.github/workflows/ci.yml` | Runs `scripts/check.sh` on every pull request, with a checksum-verified Rokit install |
| `.github/workflows/main-guard.yml` | Flags pushes to `main` that did not come from a merged pull request |
| `.githooks/` | Refuse commits and pushes on `main` (the first push of a new repo is allowed) |
| `AGENTS.md`, `CLAUDE.md` | Rules for coding agents |
| `docs/DEVELOPMENT.md` | Setup, daily loop, layout, rules and known pitfalls |
| `.cckit.json` | The kit version, your answers and the list of files cckit manages |

Files that cckit manages start with a `managed by cckit` comment. JSON files can't hold comments, so they are listed in `.cckit.json` instead. `src/`, `tests/GameInfo.spec.luau`, `default.project.json` and `README.md` are starter files: they are yours to change.

## Options

```
cckit init [dir] --name NAME [--group ID | --user ID] [--place ID] [--universe ID]
                 [--yes] [--force] [--no-install]
cckit doctor [dir] [--json]
cckit version
```

- `--yes` never prompts and fails if `--name` is missing.
- `--force` allows a folder that already has files. Existing files are still never overwritten: cckit lists any clashes and stops.
- `--no-install` skips `rokit install` and `scripts/check.sh`.

Exit codes: `0` ok, `1` invalid input or folder (for doctor: a check failed), `2` a tool or check failed.

## Requirements

- macOS, Linux or Windows (Studio checks apply to macOS and Windows)
- git
- [Rokit](https://github.com/rojo-rbx/rokit), unless you pass `--no-install`
- bash and curl, for `scripts/check.sh` (on Windows, Git Bash)
- Roblox Studio, for syncing and playtesting

## Support

cckit is maintained for Crescent Calling projects and was extracted from one of its games. Issues are welcome; support is best effort. Security problems: see [SECURITY.md](SECURITY.md). Contributions: see [CONTRIBUTING.md](CONTRIBUTING.md).

## License

MIT. See [LICENSE](LICENSE).
