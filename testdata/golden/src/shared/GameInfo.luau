--!strict
-- Build identity shared by server and client. Pure Luau: no Roblox APIs, so it runs under Lune tests too.

export type Version = {
	major: number,
	minor: number,
	patch: number,
}

local GameInfo = {}

GameInfo.NAME = "Moon Garden"
GameInfo.VERSION = table.freeze({ major = 0, minor = 1, patch = 0 }) :: Version

-- Formats a version as "major.minor.patch".
function GameInfo.formatVersion(version: Version): string
	return string.format("%d.%d.%d", version.major, version.minor, version.patch)
end

-- Short build label shown in logs and in Studio checks, e.g. "Moon Garden v0.1.0".
function GameInfo.label(): string
	return string.format("%s v%s", GameInfo.NAME, GameInfo.formatVersion(GameInfo.VERSION))
end

return table.freeze(GameInfo)
