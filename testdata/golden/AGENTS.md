<!-- managed by cckit v0.0.0-golden -->
# Moon Garden: agent guide

Roblox game, built code-first with Rojo. How to build, sync and test is in `docs/DEVELOPMENT.md`; read it before changing code.

## Roblox IDs

| What | ID |
| --- | --- |
| Owner | Group 1001 |
| Place | 2002 |
| Universe | 3003 |

## Essentials

- The repo is the source of truth. Edit files under `src/`; Rojo syncs them into Studio. Never hand-edit synced scripts in Studio.
- Before Roblox work, load the relevant Roblox Studio MCP skills and best-practice guidance; prefer current APIs over remembered ones.
- Verify in Studio through the MCP: playtest, read the console, and capture a screenshot or video as evidence for the owner.
- Run `scripts/check.sh` before every commit. It must pass.
- Put rules and math in pure modules under `src/shared` and cover them with Lune specs in `tests/`.
- Never claim frame rate, memory or draw calls are validated unless a measurement ran on the target device. Studio playtest numbers are not player-device numbers.
- Never commit on or push to `main`, and never use `--no-verify`. Work on a branch and open a pull request; the owner merges.
- Files marked "managed by cckit" come from the project kit. Change them deliberately and say so in the pull request.
