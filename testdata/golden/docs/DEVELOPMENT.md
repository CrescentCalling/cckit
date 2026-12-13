<!-- managed by cckit v0.0.0-golden -->
# Development environment

Moon Garden is code-first. This repo is the source of truth; Roblox Studio is where the code runs and gets playtested.

| Piece | Role |
| --- | --- |
| Git + GitHub | Source of truth, history, pull requests, CI |
| Rokit (`rokit.toml`) | Pins every tool version for this repo |
| Rojo | Syncs `src/` into Studio live, and builds the place file |
| Roblox Studio MCP | Lets agents run Luau, playtest, read the console and capture screenshots in Studio |
| StyLua, Selene, luau-lsp | Format, lint, type check |
| Lune | Runs unit tests for pure shared modules |

## One-time setup

1. Install [Rokit](https://github.com/rojo-rbx/rokit), then open a new terminal.
2. From the repo root: `rokit install` (installs the tools pinned in `rokit.toml`).
3. Install the Rojo Studio plugin that matches the CLI: `rojo plugin install`. Remove any Rojo plugin installed from the Creator Store (Studio, Plugins > Manage Plugins) so only one copy runs.
4. In Studio, enable the Studio MCP server (Assistant > Manage MCP Servers) and allow the permissions your agents need.
5. Turn on the repo's git hooks: `git config core.hooksPath .githooks` (`cckit init` already did this in the clone it created).

`cckit doctor` checks most of this and prints a one-line fix for anything missing.

## Daily loop

1. `rojo serve` from the repo root.
2. In Studio, open the Rojo panel and click **Connect**. `src/` now syncs live.
3. Agents edit files in `src/`; changes appear in Studio within a second.
4. Agents playtest and inspect through the Studio MCP: start Play, read console output, run Luau, take screenshots.
5. Run `scripts/check.sh` before committing. CI runs the same script on every pull request and on every push to `main`.

## Layout

| Folder | Syncs to | Use |
| --- | --- | --- |
| `src/shared` | `ReplicatedStorage.Shared` | Modules used by server and client |
| `src/server` | `ServerScriptService.Server` | Server scripts and modules |
| `src/client` | `StarterPlayer.StarterPlayerScripts.Client` | Client scripts and modules |
| `tests` | not synced | Lune unit tests (`*.spec.luau`) for pure modules |
| `scripts` | not synced | `check.sh`, the one command that runs every check |

The project file also defines a minimal Workspace (a baseplate and a spawn), so a place built from a fresh clone with `rojo build` is playable. Other Workspace content in Studio is left alone by the sync; anything that should last belongs in the repo.

File names follow Rojo: `*.server.luau` is a Script, `*.client.luau` is a LocalScript, other `*.luau` files are ModuleScripts, and a folder with `init.luau` becomes that module.

## Checks

`scripts/check.sh` runs, in order: StyLua (format), Selene (lint, against the pinned Roblox standard library in `roblox.yml`), `rojo build`, luau-lsp (type check, with Roblox type definitions pinned by commit and checksum), and the Lune specs in `tests/`. To refresh `roblox.yml`, run `selene generate-roblox-std` and commit the result. To bump luau-lsp, change `rokit.toml` and the three pinned values at the top of `scripts/check.sh` together.

## Rules

- **Files win.** Rojo overwrites synced instances, so never hand-edit a synced script in Studio. Change the file.
- **Anything that must persist lives in the repo.** If an agent builds something in Studio through the MCP, turn it into code or a model file under `src/` before calling it done.
- **Keep logic testable.** Put rules and math in pure ModuleScripts under `src/shared` with no Roblox API calls, and cover them with Lune specs. Keep Roblox-specific glue thin.
- **Requires.** Inside `src`, prefer relative string requires (`require("./Sibling")`), which work in both Roblox and Lune. Entry scripts may use service paths.
- **Branches and PRs.** Work on a short-lived branch, open a pull request, merge when CI is green. Pull requests are squash-merged and the branch is deleted on merge.

## Pull requests on main

Main changes only through squash-merged pull requests. GitHub's free plan cannot enforce this on a private repo, so these best-effort guards stand in for branch protection:

- `.githooks/pre-commit` refuses commits on `main`, and `.githooks/pre-push` refuses pushes to `main` (enabled by setup step 5). They only work in clones that ran that step. The first push of a new repo, which creates `main` with only the scaffold commit, is allowed.
- The **Main guard** workflow fails if a push to `main` is forced, moves it backwards, or adds a commit that is not a pull request's squash merge. GitHub notifies whoever triggered the run, depending on their notification settings, so check the Actions tab after anything unusual.
- `AGENTS.md` tells every agent to use branches and pull requests.

These are detection, not prevention. A direct push can use `--no-verify`, skip workflows with a `[skip ci]` message, or edit the guard itself, and the guard runs from the pushed revision.

### Real enforcement on a public repo

GitHub rulesets block these pushes instead of only flagging them. They work on public repos on every plan, and on private repos only on paid plans. Set one up after the first push, once `main` exists on GitHub:

1. In the repo on GitHub, open **Settings > Rules > Rulesets > New ruleset > New branch ruleset**.
2. Name it `main`, set **Enforcement status** to **Active**, and under **Target branches** add **Include default branch**.
3. Turn on **Restrict deletions**, **Block force pushes**, **Require a pull request before merging** (under its options, allow only the **Squash** merge method) and **Require status checks to pass**. Add the status check `check`, the CI job. It shows up in the list once CI has run at least once.
4. Leave the bypass list empty, so the rule applies to admins too. Save.
5. Test it: a direct `git push` to `main` with the hooks skipped should now be rejected by GitHub.

Keep the hooks and the Main guard as well. The hooks fail faster, before anything leaves your machine, and the guard still covers anything the ruleset misses.

## Known pitfalls

- **Rojo can crash when a branch switch deletes a watched file.** Restart `rojo serve`, then click **Connect** again in Studio.
- **An MCP server added to Claude Code mid-session is only loaded at startup.** Restart with `claude --continue` to keep the conversation.
- **`codex exec` rejects approval requests.** Run it with a sandbox setting that already covers the task.
- **Studio playtest numbers are not player-device numbers.** Frame time and memory in a Studio playtest include the editor, the server and the client in one process.
- **Lune cannot read some properties from saved place files** (for example `MeshPart.CollisionFidelity`). Check those in Studio instead.
- **Untracked local tool folders make `git status` dirty** (for example `.claude/`). Keep them in `.gitignore`.

## Not automated yet

- Publishing the place to Roblox (universe 3003): needs an Open Cloud key and a deploy workflow.
- Studio-side integration tests run through the MCP, not in CI.
- Real-device performance (desktop player, mobile).
