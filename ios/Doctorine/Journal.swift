import Foundation

enum JournalError: Error {
  case invalidPairing, invalidEntry, unavailable, conflict
}

struct Pairing: Codable, Equatable {
  let origin: URL
  let account: Int32
  let client: Int32
  let journalRevision: Int32

  init(origin: String, account: Int32, client: Int32, journalRevision: Int32) throws {
    guard account > 0, client > 0, journalRevision > 0,
      let url = URLComponents(string: origin),
      url.scheme == "https", let host = url.host, !host.isEmpty,
      url.user == nil, url.password == nil, url.query == nil, url.fragment == nil,
      url.path.isEmpty || url.path == "/", (1...65535).contains(url.port ?? 443),
      let base = url.url
    else { throw JournalError.invalidPairing }
    self.origin = base
    self.account = account
    self.client = client
    self.journalRevision = journalRevision
  }

  static func validKey(_ value: String) -> Bool {
    value.utf8.count == 49 && value.hasPrefix("dsync_")
      && value.dropFirst(6).utf8.allSatisfy {
        (65...90).contains($0) || (97...122).contains($0) || (48...57).contains($0)
          || $0 == 45 || $0 == 95
      }
  }
}

enum Kind: String, CaseIterable, Codable {
  case checkIn = "check_in"
  case nap, meal, caffeine, hobby, symptom, supplement
  case missed = "supplement_missed"
  case sensory = "sensory_load"

  var title: String { rawValue.replacingOccurrences(of: "_", with: " ").capitalized }
}

enum Rating: String, Codable, CaseIterable {
  case energy, mood, sleepiness, interest, focus, pleasure, overload
  case morningRest = "morning_rest"
  case initiation = "initiation_difficulty"
  case day = "day_rating"

  var title: String { rawValue.replacingOccurrences(of: "_", with: " ").capitalized }
}

struct Entry: Codable, Identifiable, Equatable {
  let id: String
  let revision: Int32
  let kind: Kind
  let observedAt: String
  let scores: [String: Int]?
  let source: String
  var day: String { String(observedAt.prefix(10)) }
  var offset: String { observedAt.hasSuffix("Z") ? "UTC" : "GMT" + observedAt.suffix(6) }
  var recordedZone: TimeZone { TimeZone(identifier: offset) ?? .gmt }
  var instant: Date? { ISO8601DateFormatter().date(from: observedAt) }

  var summary: String {
    guard let (key, value) = scores?.first, let rating = Rating(rawValue: key) else {
      return kind.title
    }
    return "\(rating.title) · \(value)/5"
  }

  init(
    kind: Kind, rating: Rating? = nil, score: Int? = nil, date: Date,
    zone: TimeZone = .current, replacing previous: Entry? = nil, newID: UUID = UUID()
  ) throws {
    if kind == .checkIn {
      guard let rating, let score, (1...5).contains(score) else { throw JournalError.invalidEntry }
      scores = [rating.rawValue: score]
    } else {
      guard rating == nil, score == nil else { throw JournalError.invalidEntry }
      scores = nil
    }
    guard (previous?.revision ?? 0) < Int32.max else { throw JournalError.invalidEntry }
    source = "device"
    id = previous?.id ?? newID.uuidString.lowercased()
    revision = (previous?.revision ?? 0) + 1
    self.kind = kind
    let formatter = ISO8601DateFormatter()
    // The device API stores a numeric offset, without a time zone identifier.
    formatter.timeZone = previous?.recordedZone ?? zone
    if let previous, previous.instant == date {
      observedAt = previous.observedAt
    } else {
      observedAt = formatter.string(from: date)
    }
  }

  init(quick: QuickRating) throws {
    guard let zone = TimeZone(secondsFromGMT: quick.offset) else { throw JournalError.invalidEntry }
    try self.init(
      kind: .checkIn, rating: Rating(rawValue: quick.metric.rawValue), score: quick.score,
      date: quick.date, zone: zone, newID: quick.id)
  }

  enum CodingKeys: String, CodingKey {
    case id = "client_id"
    case observedAt = "observed_at"
    case source, revision, kind, scores
  }
}

private struct Upload: Encodable {
  let account: Int32
  let cursor: Int64
  let entries: [Entry]

  enum CodingKeys: String, CodingKey {
    case account = "account_id"
    case cursor, entries
  }
}

struct Receipt: Decodable { let cursor: Int64 }

struct Journal: Codable {
  enum Resolution { case retry, setAside }

  let pairing: Pairing
  var quickAccess: QuickAccess?
  private(set) var history: [String: Entry] = [:]
  private(set) var pending: [Entry] = []
  private(set) var cursor: Int64 = 0
  private(set) var inFlight: Data?
  private(set) var conflicts: Set<String> = []
  private(set) var paused = false
  private(set) var denied = false
  private(set) var retryAt: Date?
  private var delay = 1.0

  init(pairing: Pairing) { self.pairing = pairing }

  var newestFirst: [Entry] {
    history.values.map { (entry: $0, instant: $0.instant ?? .distantPast) }
      .sorted { lhs, rhs in
        if lhs.instant == rhs.instant { return lhs.entry.id < rhs.entry.id }
        return lhs.instant > rhs.instant
      }
      .map { $0.entry }
  }

  mutating func save(_ entry: Entry) throws {
    guard !denied, !conflicts.contains(entry.id),
      history[entry.id]?.revision ?? 0 == entry.revision - 1
    else { throw JournalError.conflict }
    history[entry.id] = entry
    pending.append(entry)
  }

  func retryDelay(now: Date) -> TimeInterval? {
    // A wall-clock correction can leave a persisted deadline beyond its original delay.
    guard let remaining = retryAt?.timeIntervalSince(now), remaining > 0, remaining <= delay
    else { return nil }
    return remaining
  }

  mutating func prepare(now: Date) throws -> Data? {
    guard !paused, !denied, let entry = pending.first, retryDelay(now: now) == nil
    else { return nil }
    if let inFlight { return inFlight }
    let upload = Upload(account: pairing.account, cursor: cursor, entries: [entry])
    inFlight = try JSONEncoder().encode(upload)
    return inFlight
  }

  mutating func receive(status: Int, body: Data, now: Date) throws {
    guard inFlight != nil, !denied, !paused else { throw JournalError.unavailable }
    switch status {
    case 200 where (try? JSONDecoder().decode(Receipt.self, from: body))?.cursor == cursor + 1:
      cursor += 1
      pending.removeFirst()
      inFlight = nil
      retryAt = nil
      delay = 1
    case 401, 403:
      denied = true
    case 400, 409:
      paused = true
    default:
      delay = min(delay * 2, 300)
      retryAt = now.addingTimeInterval(delay)
    }
  }

  // Only the owner can reconcile a rejected replay with the server cursor.
  mutating func resolve(_ action: Resolution, confirmedCursor: Int64) throws {
    guard paused, let id = pending.first?.id,
      confirmedCursor == cursor || confirmedCursor == cursor + 1
    else { throw JournalError.conflict }
    if action == .setAside {
      conflicts.insert(id)
      pending.removeAll { $0.id == id }
    }
    if action == .setAside || cursor != confirmedCursor { inFlight = nil }
    cursor = confirmedCursor
    paused = false
    retryAt = nil
    delay = 1
  }
}
