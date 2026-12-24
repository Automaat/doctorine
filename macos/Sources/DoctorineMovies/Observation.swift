import Foundation

struct Playback: Equatable {
  let session, movie: String
  let time: Date
  let paused: Bool
  let position: Double
}

struct Day: Codable, Equatable {
  enum CodingKeys: String, CodingKey {
    case observedPlaybacks = "movies"
    case offset, seconds, revision, dirty
  }

  let offset: Int
  var observedPlaybacks = 0
  var seconds = 0
  var revision = 0
  var dirty = false

  var values: [String: Int] {
    ["movies": observedPlaybacks, "watching_seconds": seconds]
  }
}

struct Observation {
  let calendar: Calendar
  private var previous: [String: Playback] = [:]
  private var lastPoll: Date?
  private var resumedAt: Date?
  private var counted: [Date: Set<String>] = [:]
  private var charged: Set<Int> = []

  init(zone: TimeZone) {
    var local = Calendar(identifier: .gregorian)
    local.timeZone = zone
    calendar = local
  }

  mutating func record(_ rows: [Playback], at now: Date, into days: inout [String: Day]) throws {
    var current: [String: Playback] = [:]
    for (session, group) in Dictionary(grouping: rows, by: \.session) {
      guard let first = group.first, group.allSatisfy({ $0 == first }),
        (0...30).contains(now.timeIntervalSince(first.time)), !first.paused
      else { continue }
      current[session] = first
    }
    defer {
      lastPoll = now
      previous = current
    }
    guard let start = lastPoll, (1...30).contains(now.timeIntervalSince(start)) else {
      // Late reports can overlap an earlier run. No activity timeline survives a restart.
      if lastPoll != nil || !days.isEmpty { resumedAt = now }
      return
    }
    // Require two fresh reports of normal-speed progress. A handoff needs a new baseline.
    var intervals: [Int: Set<String>] = [:]
    for (id, row) in current {
      guard let before = previous[id], before.movie == row.movie else { continue }
      let elapsed = row.time.timeIntervalSince(before.time)
      let progress = row.position - before.position
      guard (1...30).contains(elapsed), progress > 0, abs(progress - elapsed) <= 2
      else { continue }
      let lowerBound = max(before.time, resumedAt ?? before.time)
      guard lowerBound < row.time else { continue }
      let from = Int(floor(lowerBound.timeIntervalSince1970))
      let to = Int(floor(row.time.timeIntervalSince1970))
      for second in from..<to { intervals[second, default: []].insert(row.movie) }
    }
    // A check-in can lag the poll by 30 s and span a further 30 s.
    let cutoff = Int(floor(now.timeIntervalSince1970)) - 60
    charged = charged.filter { $0 >= cutoff }
    counted = counted.filter {
      $0.key >= calendar.startOfDay(for: Date(timeIntervalSince1970: Double(cutoff)))
    }
    for (second, movies) in intervals {
      let midnight = calendar.startOfDay(for: Date(timeIntervalSince1970: Double(second)))
      let parts = calendar.dateComponents([.year, .month, .day], from: midnight)
      guard let year = parts.year, let month = parts.month, let date = parts.day
      else { throw MovieError.unavailable }
      let key = String(format: "%04d-%02d-%02d", year, month, date)
      let offset = calendar.timeZone.secondsFromGMT(for: midnight) / 60
      var day = days[key] ?? Day(offset: offset)
      // Merge simultaneous streams and delayed reports without retaining activity on disk.
      if charged.insert(second).inserted { day.seconds += 1 }
      day.observedPlaybacks += movies.subtracting(counted[midnight] ?? []).count
      guard day.offset == offset, day.seconds <= 90_000, day.observedPlaybacks <= 10_000
      else { throw MovieError.conflict }
      counted[midnight, default: []].formUnion(movies)
      day.dirty = true
      days[key] = day
    }
  }
}
