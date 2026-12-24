local function valid(time)
    return type(time) == "number" and time > -math.huge and time < math.huge
end

return function(photos, date)
    local seen, captures, days, keys = {}, {}, {}, {}
    local function dayAt(time)
        local y, m, d = date.timestampToComponents(time)
        local key = string.format("%04d-%02d-%02d", y, m, d)
        if not days[key] then
            assert(#keys < 10)
            local midnight = date.timeFromComponents(y, m, d, 0, 0, 0, "local")
            local utc = date.timeFromComponents(y, m, d, 0, 0, 0, 0)
            local offset = (utc - midnight) / 60
            assert(offset % 1 == 0 and math.abs(offset) <= 840)
            days[key] = { start = midnight, offset = offset }
            table.insert(keys, key)
        end
        return days[key]
    end

    for _, photo in ipairs(photos) do
        local id = photo.localIdentifier
        if id and not seen[id] and photo:getRawMetadata("isVirtualCopy") == false then
            seen[id] = true
            local format = photo:getRawMetadata("fileFormat")
            if format and format ~= "VIDEO" then
                local capture = photo:getRawMetadata("dateTimeOriginal")
                if valid(capture) then
                    table.insert(captures, math.floor(capture))
                end
                if (photo:getRawMetadata("editCount") or 0) > 0 then
                    local edit = photo:getRawMetadata("lastEditTime")
                    if valid(edit) then
                        local day = dayAt(edit)
                        day.edits = (day.edits or 0) + 1
                    end
                end
            end
        end
    end

    table.sort(captures)
    local previous, priorDay
    for _, time in ipairs(captures) do
        local day = dayAt(time)
        day.captures = (day.captures or 0) + 1
        if previous and time > previous and time - previous <= 900 then
            local start = math.max(previous, day.start)
            if start > previous then
                priorDay.seconds = (priorDay.seconds or 0) + start - previous
            end
            if time > start then
                day.seconds = (day.seconds or 0) + time - start
            end
        end
        previous, priorDay = time, day
    end

    table.sort(keys)
    local rows = {}
    for _, key in ipairs(keys) do
        local day = days[key]
        table.insert(rows, table.concat({
            "LRC1", key, string.format("%d", day.offset),
            day.captures or "-", day.edits or "-", day.seconds and string.format("%d", day.seconds) or "-",
        }, " "))
    end
    return rows
end
