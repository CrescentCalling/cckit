--!strict
-- Client entry point. Controllers are started from here as they are added.

local ReplicatedStorage = game:GetService("ReplicatedStorage")

local GameInfo = require(ReplicatedStorage.Shared.GameInfo)

print(`[Client] {GameInfo.label()} started`)
