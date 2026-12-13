--!strict
-- Server entry point. Systems are started from here as they are added.

local ReplicatedStorage = game:GetService("ReplicatedStorage")

local GameInfo = require(ReplicatedStorage.Shared.GameInfo)

workspace:SetAttribute("BuildLabel", GameInfo.label())
print(`[Server] {GameInfo.label()} started`)
