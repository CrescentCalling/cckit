#!/usr/bin/env bash
# managed by cckit v0.0.0-golden
# Runs every automated check: format, lint, Rojo build, type check and unit tests.
# Usage: scripts/check.sh   (from the repo root; tools come from rokit.toml)
set -euo pipefail
cd "$(dirname "$0")/.."

# Roblox type definitions, pinned to the commit behind luau-lsp tag 1.70.1 (the
# version in rokit.toml) and verified by checksum. Bump all three together.
LUAU_LSP_VERSION="1.70.1"
LUAU_LSP_COMMIT="0382dc76ca9b73df3c8e7c9cd85a8dd493cbd0ae"
TYPES_SHA256="2857efa8245485f8c25c19c018ee1ef9b46afab4efd2ea70fc3257cd3faf7080"
TYPES_FILE="build/globalTypes-${LUAU_LSP_VERSION}.d.luau"
TYPES_URL="https://raw.githubusercontent.com/JohnnyMorganz/luau-lsp/${LUAU_LSP_COMMIT}/scripts/globalTypes.d.luau"

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d " " -f 1
	else
		shasum -a 256 "$1" | cut -d " " -f 1
	fi
}

echo "==> StyLua (format)"
stylua --check src tests

echo "==> Selene (lint)"
selene src tests

echo "==> Rojo build"
mkdir -p build
rojo build default.project.json -o build/place.rbxl

echo "==> luau-lsp (type check)"
rojo sourcemap default.project.json -o sourcemap.json
if [ ! -f "$TYPES_FILE" ] || [ "$(sha256 "$TYPES_FILE")" != "$TYPES_SHA256" ]; then
	rm -f "$TYPES_FILE"
	curl -sSfL "$TYPES_URL" -o "$TYPES_FILE.part"
	if [ "$(sha256 "$TYPES_FILE.part")" != "$TYPES_SHA256" ]; then
		rm -f "$TYPES_FILE.part"
		echo "Type definitions failed checksum verification." >&2
		exit 1
	fi
	mv "$TYPES_FILE.part" "$TYPES_FILE"
fi
luau-lsp analyze --sourcemap=sourcemap.json --definitions="$TYPES_FILE" \
	--base-luaurc=.luaurc --flag:LuauSolverV2=true src

echo "==> Lune (unit tests)"
lune run tests/run

echo "All checks passed."
