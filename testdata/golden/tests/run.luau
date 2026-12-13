--!strict
-- managed by cckit v0.0.0-golden
-- Runs every tests/*.spec.luau under Lune. Specs cover pure shared modules (no Roblox APIs).
-- Usage: lune run tests/run [filter]
local fs = require("@lune/fs")
local process = require("@lune/process")

local filter = process.args[1]

local function fmt(v: any): string
	return if type(v) == "string" then string.format("%q", v) else tostring(v)
end

local expect = {}
function expect.equal(actual: any, expected: any)
	if actual ~= expected then
		error(string.format("expected %s, got %s", fmt(expected), fmt(actual)), 2)
	end
end
function expect.truthy(value: any)
	if not value then
		error(string.format("expected truthy, got %s", fmt(value)), 2)
	end
end
function expect.falsy(value: any)
	if value then
		error(string.format("expected falsy, got %s", fmt(value)), 2)
	end
end
function expect.near(actual: number, expected: number, tolerance: number?)
	local tol = tolerance or 1e-6
	-- Written as "not <=" so a NaN result fails instead of slipping through.
	if not (math.abs(actual - expected) <= tol) then
		error(string.format("expected %s within %s of %s", fmt(actual), fmt(tol), fmt(expected)), 2)
	end
end
function expect.throws(fn: () -> ()): string
	local ok, err = pcall(fn)
	if ok then
		error("expected the function to throw, but it returned normally", 2)
	end
	return tostring(err)
end
function expect.deepEqual(actual: any, expected: any)
	local function eq(a: any, b: any): boolean
		if a == b then
			return true
		end
		if type(a) ~= "table" or type(b) ~= "table" then
			return false
		end
		for k, v in a do
			if not eq(v, b[k]) then
				return false
			end
		end
		for k in b do
			if a[k] == nil then
				return false
			end
		end
		return true
	end
	if not eq(actual, expected) then
		error("tables are not deeply equal", 2)
	end
end

local totals = { run = 0, passed = 0, failed = 0 }
local specs = {}
for _, name in fs.readDir("tests") do
	if string.match(name, "%.spec%.luau$") and (filter == nil or string.find(name, filter, 1, true)) then
		table.insert(specs, name)
	end
end
table.sort(specs)

for _, name in specs do
	local okRequire, spec = pcall(require, "./" .. string.gsub(name, "%.luau$", ""))
	if not okRequire or type(spec) ~= "function" then
		totals.run += 1
		totals.failed += 1
		print(string.format("[FAIL] %s | spec did not return a function: %s", name, tostring(spec)))
		continue
	end
	local t = { expect = expect }
	function t.test(caseName: string, fn: () -> ())
		totals.run += 1
		local ok, err = pcall(fn)
		if ok then
			totals.passed += 1
			print(string.format("[PASS] %s > %s", name, caseName))
		else
			totals.failed += 1
			print(string.format("[FAIL] %s > %s | %s", name, caseName, tostring(err)))
		end
	end
	local okRun, runErr = pcall(spec, t)
	if not okRun then
		totals.run += 1
		totals.failed += 1
		print(string.format("[FAIL] %s | error while building cases: %s", name, tostring(runErr)))
	end
end

print(string.format("[SUMMARY] %d run, %d passed, %d failed", totals.run, totals.passed, totals.failed))
process.exit(if totals.failed == 0 and totals.run > 0 then 0 else 1)
