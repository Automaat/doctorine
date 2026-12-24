local dialogs = import "LrDialogs"
local tasks = import "LrTasks"
local view = import "LrView"
local summarize = require "Summary"

local function preview()
    if dialogs.confirm("Read the selected originals once?",
        "Use capture and last edit times for a local preview. Nothing is sent.",
        "Preview", "Cancel") ~= "ok" then return end
    local catalog = import("LrApplication").activeCatalog()
    -- Without an active photo getTargetPhotos returns the entire filmstrip.
    if not catalog or not catalog:getTargetPhoto() then
        dialogs.message("Select original photos first.")
        return
    end
    local rows = summarize(catalog:getTargetPhotos(), import "LrDate")
    if #rows == 0 then
        dialogs.message("No supported times on selected originals.")
        return
    end
    local f = view.osFactory()
    local contents = {
        f:static_text { title = "Day · UTC offset (min) · captures · last edits · inferred seconds" },
        f:static_text { title = "Partial totals. A dash means unknown. Imports unavailable." },
        f:static_text { title = "Enter one row per day in Doctorine Photography. Keep these totals private." },
    }
    for _, row in ipairs(rows) do
        table.insert(contents, f:edit_field { value = row, width_in_chars = 47 })
    end
    dialogs.presentModalDialog {
        title = "Photography preview", contents = f:column(contents), actionVerb = "Close",
        cancelVerb = "< exclude >",
    }
end

tasks.startAsyncTask(function()
    if not tasks.pcall(preview) then
        dialogs.message("Preview unavailable. Check access or select fewer days and try again.")
    end
end)
