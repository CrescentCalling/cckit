--!strict
-- Tests for src/shared/GameInfo. A starting example: add one spec per pure shared module.
local GameInfo = require("../src/shared/GameInfo")

return function(t)
	local expect = t.expect

	-- Formats each component in major.minor.patch order.
	t.test("formats a version as major.minor.patch", function()
		expect.equal(GameInfo.formatVersion({ major = 1, minor = 2, patch = 3 }), "1.2.3")
	end)

	-- Zero components are kept, not dropped.
	t.test("keeps zero components", function()
		expect.equal(GameInfo.formatVersion({ major = 0, minor = 0, patch = 0 }), "0.0.0")
	end)

	-- The label combines the game name and the current version.
	t.test("label includes name and version", function()
		expect.equal(GameInfo.label(), GameInfo.NAME .. " v" .. GameInfo.formatVersion(GameInfo.VERSION))
	end)

	-- The shared module cannot be changed at runtime.
	t.test("module table is frozen", function()
		expect.throws(function()
			(GameInfo :: any).NAME = "Other"
		end)
	end)
end
