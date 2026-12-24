import Foundation
import TabularData

enum MusicError: Error, Equatable {
  case unavailable, invalid, locked, unpaired, pending, paused, retry, cancelled
}

struct MusicDay: Codable, Equatable {
  let day: String
  let offset: Int
  let values: [String: Int]
}

struct Listening {
  private struct Window {
    let span: DateInterval
    let played: TimeInterval
  }

  private struct Day {
    var windows: [Window] = []
    var plays = Set<Date>()
    var skips = Set<Date>()
    var unknownReason = false
    var zero = false
    var uncertainUntil = Date.distantPast

    func values(allowZero: Bool) -> [String: Int] {
      var result: [String: Int] = [:]
      if !plays.isEmpty || !skips.isEmpty {
        result["plays"] = plays.count
        if !unknownReason || !skips.isEmpty { result["skips"] = skips.count }
      }
      let seconds = Int(listeningSeconds)
      if seconds > 0 || (allowZero && (zero || !windows.isEmpty)) {
        result["listening_seconds"] = seconds
      }
      return result
    }

    // A paused event has a known duration but unknown placement within its window.
    // For each overlap group keep the stronger lower bound, never add both.
    private var listeningSeconds: Double {
      var total = 0.0
      var continuous = 0.0
      var longest = 0.0
      var groupEnd = Date.distantPast
      var continuousEnd = Date.distantPast
      for window in windows.sorted(by: { $0.span.start < $1.span.start }) {
        let span = window.span
        if span.start >= groupEnd {
          total += max(continuous, longest)
          continuous = 0
          longest = 0
        }
        groupEnd = max(groupEnd, span.end)
        longest = max(longest, window.played)
        if window.played == span.duration {
          continuous += max(0, span.end.timeIntervalSince(max(continuousEnd, span.start)))
          continuousEnd = max(continuousEnd, span.end)
        }
      }
      return total + max(continuous, longest)
    }
  }

  private var calendar = Calendar(identifier: .gregorian)
  private var days = [Date: Day]()

  init(zone: TimeZone = .current) {
    calendar.timeZone = zone
  }

  mutating func record(start: Date, end: Date) throws {
    guard end > start, end.timeIntervalSince(start) <= 90000 else { throw MusicError.invalid }
    var cursor = start
    while cursor < end {
      guard let day = calendar.dateInterval(of: .day, for: cursor), day.end > cursor else {
        throw MusicError.invalid
      }
      let span = DateInterval(start: cursor, end: min(day.end, end))
      days[day.start, default: Day()].windows.append(Window(span: span, played: span.duration))
      cursor = span.end
    }
  }

  func preview() throws -> [MusicDay] {
    let format = DateFormatter()
    format.locale = Locale(identifier: "en_US_POSIX")
    format.calendar = calendar
    format.timeZone = calendar.timeZone
    format.dateFormat = "yyyy-MM-dd"
    guard !days.isEmpty else { throw MusicError.unavailable }
    // Carry uncertainty across midnight without creating days for unplaced playback.
    var uncertainUntil = Date.distantPast
    return try days.sorted(by: { $0.key < $1.key }).compactMap { key, day in
      uncertainUntil = max(uncertainUntil, day.uncertainUntil)
      let values = day.values(allowZero: key >= uncertainUntil)
      guard !values.isEmpty else { return nil }
      let offset = calendar.timeZone.secondsFromGMT(for: key) / 60
      guard (-840...840).contains(offset), values["plays", default: 0] <= 10000,
        values["skips", default: 0] <= 10000, values["listening_seconds", default: 0] <= 90000
      else { throw MusicError.invalid }
      return MusicDay(day: format.string(from: key), offset: offset, values: values)
    }
  }

  mutating func read(_ csv: Data) throws {
    let fields = [
      "Event Type", "Event Start Timestamp", "Event End Timestamp",
      "Play Duration Milliseconds", "End Reason Type",
    ]
    let types = Dictionary(uniqueKeysWithValues: fields.map { ($0, CSVType.string) })
    let rows = try DataFrame(csvData: csv, columns: fields, types: types)
    guard Set(rows.columns.map(\.name)) == Set(fields) else { throw MusicError.invalid }
    let plain = ISO8601DateFormatter()
    let precise = ISO8601DateFormatter()
    precise.formatOptions.insert(.withFractionalSeconds)
    func date(_ field: Any?) -> Date? {
      guard let text = field as? String else { return nil }
      return precise.date(from: text) ?? plain.date(from: text)
    }

    for row in rows.rows where row["Event Type"] as? String == "PLAY_END" {
      guard let start = date(row["Event Start Timestamp"]) else { throw MusicError.invalid }
      guard let interval = calendar.dateInterval(of: .day, for: start) else {
        throw MusicError.invalid
      }
      let day = interval.start
      let reason = row["End Reason Type"] as? String
      if reason == "TRACK_SKIPPED_FORWARDS" || reason == "TRACK_SKIPPED_BACKWARDS" {
        days[day, default: Day()].skips.insert(start)
      } else {
        days[day, default: Day()].plays.insert(start)
        if reason == nil { days[day]?.unknownReason = true }
      }
      let end = date(row["Event End Timestamp"])
      var uncertainUntil = max(interval.end, end ?? interval.end)
      if let raw = row["Play Duration Milliseconds"] as? String {
        guard let ms = Int(raw), (0...90_000_000).contains(ms) else { throw MusicError.invalid }
        if ms == 0 {
          days[day]?.zero = true
          continue
        }
        let played = Double(ms) / 1000
        if let end, end > start {
          let elapsed = end.timeIntervalSince(start)
          if abs(elapsed - played) < 0.001 {
            try record(start: start, end: min(end, start.addingTimeInterval(played)))
            continue
          }
          if played < elapsed, end <= interval.end {
            let window = Window(span: DateInterval(start: start, end: end), played: played)
            days[day]?.windows.append(window)
            continue
          }
        }
        // Even without a usable end, playback cannot fit in a shorter span.
        // This bound rules out zero without placing any listening seconds.
        uncertainUntil = max(uncertainUntil, start.addingTimeInterval(played))
      }
      let previous = days[day]?.uncertainUntil ?? .distantPast
      days[day]?.uncertainUntil = max(previous, uncertainUntil)
    }
  }
}
