import Foundation

enum Category: String, CaseIterable, Codable {
  case coding, work, editing, hobby

  var apps: [String] {
    switch self {
    case .coding: ["com.apple.dt.Xcode", "com.microsoft.VSCode", "com.jetbrains.intellij"]
    case .work: ["com.apple.iWork.Pages", "com.apple.iWork.Numbers", "com.microsoft.Word"]
    case .editing:
      ["com.adobe.LightroomClassicCC7", "com.adobe.lightroomCC", "com.adobe.Photoshop"]
    case .hobby: ["com.apple.garageband10", "com.apple.logic10", "org.blenderfoundation.blender"]
    }
  }

  var metric: String? { self == .work ? nil : rawValue + "_seconds" }
}

struct Sample {
  let time: Date
  let process: Int32
  let category: Category?

  static func foreground(
    at time: Date, process: Int32, bundle: String?, idle: Double,
    selected: Set<Category>
  ) -> Sample? {
    guard let bundle, process > 0, idle.isFinite, idle >= 0 else { return nil }
    let category = idle < 300 ? selected.first { $0.apps.contains(bundle) } : nil
    return Sample(time: time, process: process, category: category)
  }
}

struct Day: Codable, Equatable {
  let day: String
  let offsetMinutes: Int
  var values: [String: Int] = [
    "active_seconds": 0, "longest_seconds": 0, "breaks": 0,
    "switches": 0, "evening_seconds": 0,
  ]
  var revision = 0
  var dirty = true

  init(start: Date, calendar: Calendar) {
    let c = calendar.dateComponents([.year, .month, .day], from: start)
    day = String(format: "%04d-%02d-%02d", c.year!, c.month!, c.day!)
    offsetMinutes = calendar.timeZone.secondsFromGMT(for: start) / 60
  }
}

// Only the preceding foreground sample lives in memory. Never serialize process identity.
struct Sampler {
  private var previous: Sample?
  private var session = 0
  private var lastProcess: Int32?
  private var lastDay: String?

  mutating func interrupt() {
    self = Sampler()
  }

  mutating func observe(
    _ sample: Sample?, selected: Set<Category>, calendar: Calendar,
    days: inout [String: Day]
  ) {
    guard let sample else {
      interrupt()
      return
    }
    defer { previous = sample }
    guard let prior = previous else { return }
    let elapsed = sample.time.timeIntervalSince(prior.time)
    if elapsed == 0 { return }
    guard elapsed > 0, elapsed <= 12 else {
      interrupt()
      return
    }

    var cursor = Date(timeIntervalSince1970: floor(prior.time.timeIntervalSince1970))
    let end = Date(timeIntervalSince1970: floor(sample.time.timeIntervalSince1970))
    while cursor < end, let interval = calendar.dateInterval(of: .day, for: cursor) {
      let stop = min(end, interval.end)
      let base = Day(start: interval.start, calendar: calendar)
      var day = days[base.day] ?? base
      let start = Int(cursor.timeIntervalSince(interval.start))
      let finish = Int(stop.timeIntervalSince(interval.start))
      let seconds = finish - start
      defer { cursor = stop }

      // Do not count the same part of a day twice after a clock or zone change.
      guard day.offsetMinutes == base.offsetMinutes, finish <= 90000,
        start >= (day.values["finish_second"] ?? 0)
      else {
        interrupt()
        continue
      }
      if lastDay != day.day {
        session = 0
        lastProcess = nil
        lastDay = day.day
      }
      for category in selected {
        if let key = category.metric, day.values[key] == nil { day.values[key] = 0 }
      }
      if let category = prior.category, selected.contains(category) {
        if let finish = day.values["finish_second"], start - finish >= 300 {
          day.values["breaks", default: 0] += 1
        }
        if let lastProcess, lastProcess != prior.process {
          day.values["switches", default: 0] += 1
        }
        lastProcess = prior.process
        session += seconds
        day.values["start_second"] = day.values["start_second"] ?? start
        day.values["finish_second"] = finish
        day.values["active_seconds", default: 0] += seconds
        day.values["longest_seconds"] = max(day.values["longest_seconds"] ?? 0, session)
        if let key = category.metric { day.values[key, default: 0] += seconds }
        if let evening = calendar.date(bySettingHour: 18, minute: 0, second: 0, of: cursor) {
          day.values["evening_seconds", default: 0] += max(
            0, Int(stop.timeIntervalSince(max(cursor, evening))))
        }
      } else {
        session = 0
        lastProcess = nil
      }
      if days[day.day] != day {
        day.dirty = true
        days[day.day] = day
      }
    }
  }
}
