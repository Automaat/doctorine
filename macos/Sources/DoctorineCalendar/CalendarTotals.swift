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

  private enum Field: String, CodingKey {
    case nextPageToken, items, unexpected

    // Keep unrequested keys visible to allKeys, including an error alongside items.
    init?(stringValue: String) {
      self = Field(rawValue: stringValue) ?? .unexpected
    }
  }

  init(from decoder: Decoder) throws {
    let page = try decoder.container(keyedBy: Field.self)
    guard !page.allKeys.contains(.unexpected) else { throw CalendarFailure.incomplete }
    items = try page.decode([Event].self, forKey: .items)
    nextPageToken =
      page.contains(.nextPageToken) ? try page.decode(String.self, forKey: .nextPageToken) : nil
    if let nextPageToken, nextPageToken.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
      throw CalendarFailure.incomplete
    }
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
