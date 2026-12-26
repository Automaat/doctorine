import CryptoKit
import Foundation

enum CalendarFailure: Error {
  case unavailable, incomplete, unauthorized, invalidSelection, cancelled, expired, conflict
}

struct DayTotal: Codable, Equatable {
  let day: String
  let offset: Int
  var values: [String: Int]
}

struct Window {
  let zone: TimeZone
  let days: [DateInterval]
  let dates: DateFormatter

  init(from: String, through: String, zone: TimeZone) throws {
    var calendar = Calendar(identifier: .gregorian)
    calendar.timeZone = zone
    let date = DateFormatter()
    date.locale = Locale(identifier: "en_US_POSIX")
    date.calendar = calendar
    date.timeZone = zone
    date.dateFormat = "yyyy-MM-dd"
    guard var start = date.date(from: from), let last = date.date(from: through),
      date.string(from: start) == from, date.string(from: last) == through,
      start <= last
    else { throw CalendarFailure.invalidSelection }
    var bounds: [DateInterval] = []
    while start <= last {
      guard bounds.count < 31, let span = calendar.dateInterval(of: .day, for: start),
        span.duration <= 90000, span.end > start,
        abs(zone.secondsFromGMT(for: start)) <= 50400,
        zone.secondsFromGMT(for: start).isMultiple(of: 60)
      else {
        throw CalendarFailure.invalidSelection
      }
      bounds.append(span)
      start = span.end
    }
    self.zone = zone
    days = bounds
    dates = date
  }
}

struct EventsPage: Decodable {
  let nextPageToken: String?
  let items: [Event]

  static func decode(_ data: Data) throws -> Self {
    let page = try JSONDecoder().decode(Self.self, from: data)
    if let token = page.nextPageToken, token.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    {
      throw CalendarFailure.incomplete
    }
    // Foundation accepts trailing commas and collapses duplicate keys before Decodable sees them.
    let expectedFields = page.nextPageToken == nil ? 1 : 2
    guard try fieldCount(in: data) == expectedFields else { throw CalendarFailure.incomplete }
    return page
  }

  private static func fieldCount(in data: Data) throws -> Int {
    guard let json = String(data: data, encoding: .utf8), !json.utf8.contains(0) else {
      throw CalendarFailure.incomplete
    }
    var characters = json.unicodeScalars.makeIterator()
    var depth = 0
    var fields = 0
    var afterComma = false
    while let character = characters.next() {
      switch character {
      case " ", "\t", "\r", "\n": continue
      case "\"":
        while let literal = characters.next(), literal != "\"" {
          if literal == "\\" { _ = characters.next() }
        }
      case "{", "[": depth += 1
      case "}", "]":
        guard !afterComma else { throw CalendarFailure.incomplete }
        depth -= 1
      case ":" where depth == 1: fields += 1
      default: break
      }
      afterComma = character == ","
    }
    return fields
  }

  struct Event: Decodable {
    let status: String
    let iCalUID: String?
    let originalStartTime: When?
    let start: When?
    let end: When?
    let endTimeUnspecified: Bool?
    let transparency: String?
    let eventType: String?
  }

  struct When: Decodable {
    let date: String?
    let dateTime: String?

    func instant(in window: Window) throws -> Date {
      if let date, dateTime == nil, let value = window.dates.date(from: date),
        window.dates.string(from: value) == date
      {
        // A date-only boundary uses the first midnight when clocks repeat it.
        return window.dates.calendar.startOfDay(for: value)
      }
      if let dateTime, date == nil {
        let parser = ISO8601DateFormatter()
        if let value = parser.date(from: dateTime) { return value }
        parser.formatOptions.insert(.withFractionalSeconds)
        if let value = parser.date(from: dateTime) { return value }
      }
      throw CalendarFailure.incomplete
    }
  }
}

struct CalendarTotals {
  private struct Span: Equatable {
    let start: Date
    let end: Date
    let meeting: Bool
  }

  let window: Window
  private var instances: [SHA256.Digest: Span] = [:]

  init(window: Window) { self.window = window }

  mutating func add(_ page: EventsPage) throws {
    for event in page.items {
      if event.status == "cancelled" || event.transparency == "transparent" { continue }
      guard ["confirmed", "tentative"].contains(event.status),
        event.transparency == nil || event.transparency == "opaque",
        let uid = event.iCalUID, !uid.isEmpty, let start = event.start, let end = event.end,
        event.endTimeUnspecified != true, (start.date == nil) == (end.date == nil)
      else {
        throw CalendarFailure.incomplete
      }
      let span = try Span(
        start: start.instant(in: window), end: end.instant(in: window),
        meeting: start.dateTime != nil && (event.eventType ?? "default") == "default")
      guard span.end >= span.start else { throw CalendarFailure.incomplete }
      // An exception keeps its original recurrence identity even when moved.
      let original = try event.originalStartTime?.instant(in: window)
      let key = SHA256.hash(
        data: try JSONEncoder().encode([uid, original.map { String($0.timeIntervalSince1970) }]))
      if let copy = instances[key], copy != span { throw CalendarFailure.incomplete }
      instances[key] = span
    }
  }

  func totals() throws -> [DayTotal] {
    let spans = instances.values.sorted { $0.start < $1.start }
    return try window.days.map { day in
      var through = day.start
      var occupied: TimeInterval = 0
      var meetings = 0
      for span in spans {
        if span.start >= day.end { break }
        if span.meeting && span.start >= day.start { meetings += 1 }
        let stop = min(span.end, day.end)
        occupied += max(0, stop.timeIntervalSince(max(through, span.start)))
        through = max(through, stop)
      }
      guard meetings <= 10000 else { throw CalendarFailure.incomplete }
      return DayTotal(
        day: window.dates.string(from: day.start),
        offset: window.zone.secondsFromGMT(for: day.start) / 60,
        values: ["busy_seconds": Int(occupied.rounded()), "meetings": meetings])
    }
  }
}
