-- Synthetic SDK only. Run from repository root.
package.path = "lightroom/Doctorine.lrplugin/?.lua;" .. package.path
local summarize = require "Summary"

local date = {}
function date.timestampToComponents(time)
    return 2026, 1, 2 + math.floor(time / 86400)
end
function date.timeFromComponents(_, _, day, _, _, _, zone)
    return (day - 2) * 86400 + (zone == "local" and 0 or 3600)
end

local function original(id, capture, edit)
    local fields = {
        fileFormat = "RAW", isVirtualCopy = false, dateTimeOriginal = capture,
        lastEditTime = edit or 20, editCount = edit and 1 or 0,
    }
    return {
        localIdentifier = id, fields = fields,
        getRawMetadata = function(_, key)
            assert(fields[key] ~= nil or key == "dateTimeOriginal", "Unexpected metadata")
            return fields[key]
        end,
    }
end

local copy, video = original(5, 5), original(6, 6)
copy.fields.isVirtualCopy = true
video.fields.fileFormat = "VIDEO"
local photos = {
    original(1, 86340, 87000), original(2, 86460), original(3, 86460), original(4, 87420),
    original(1, 86340, 87000), copy, video, original(7, 85440), original(8, nil, 172810),
}
local expected = {}
for line in io.lines("lightroom/preview.txt") do table.insert(expected, line) end
assert(table.concat(summarize(photos, date), "\n") == table.concat(expected, "\n"))
assert(#summarize({ original(9), copy, video }, date) == 0)
assert(summarize({ original(1, 0), original(2, 901) }, date)[1] == "LRC1 2026-01-02 60 2 - -")

local selected, allow, failed, previews, reads = false, false, false, 0, 0
local catalog = {
    getTargetPhoto = function() return selected and photos[1] or nil end,
    getTargetPhotos = function()
        reads = reads + 1
        assert(selected)
        if failed then error("Access withdrawn") end
        return photos
    end,
}
local lastMessage
local sdk = {
    LrDate = date,
    LrApplication = { activeCatalog = function() return catalog end },
    LrTasks = { pcall = pcall, startAsyncTask = function(run) run() end },
    LrView = { osFactory = function()
        local field = function(_, args) return args end
        return { column = field, static_text = field, edit_field = field }
    end },
    LrDialogs = {
        confirm = function() return allow and "ok" or "cancel" end,
        message = function(message) lastMessage = message end,
        presentModalDialog = function(dialog)
            for i, row in ipairs(expected) do assert(dialog.contents[i + 3].value == row) end
            previews = previews + 1
        end,
    },
}
function import(name) return assert(sdk[name]) end
local function run()
    local info = dofile("lightroom/Doctorine.lrplugin/Info.lua")
    dofile("lightroom/Doctorine.lrplugin/" .. info.LrLibraryMenuItems[1].file)
end
run()
assert(reads == 0)
allow = true
run()
assert(reads == 0 and lastMessage:find("Select original"))
selected = true
run()
assert(reads == 1 and previews == 1)
failed = true
run()
assert(reads == 2 and previews == 1 and lastMessage:find("Preview unavailable"))
print("Lightroom synthetic selection and daily totals passed")
