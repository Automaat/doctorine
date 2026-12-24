import DoctorineSync
import Foundation

struct Grant: Codable, Equatable {
  let origin: URL
  let account: Int
  let client: Int
  let consent: Int
  private(set) var pairing = UUID()
}

struct MusicQueue: Codable {
  private static let retryDelay: TimeInterval = 60

  struct Saved: Codable {
    let total: MusicDay
    let revision: Int
  }

  struct Conflict: Codable {
    let request: Data
    // Older held requests lack evidence of a manual cursor choice. Keep them local.
    let usedManualCursor: Bool?
    var later: [MusicDay] = []
  }

  let grant: Grant
  // Only receipts move cursor. A manual selection can be corrected after restart.
  private(set) var cursor = 0
  private(set) var selectedCursor: Int?
  var uploadCursor: Int { selectedCursor ?? cursor }
  private(set) var pending: Data?
  private(set) var stopped: Int?
  private(set) var retryAfter: Date?
  private var saved = [String: Saved]()
  // Queues created before conflict recovery have no held days.
  private var held: [String: Conflict]?
  var conflicts: [String: Conflict] { held ?? [:] }

  init(grant: Grant) { self.grant = grant }

  func previous(_ day: String) -> MusicDay? { saved[day]?.total }

  mutating func enqueue(_ total: MusicDay) throws {
    guard stopped == nil else { throw MusicError.paused }
    guard pending == nil else { throw MusicError.pending }
    if let conflict = held?[total.day] {
      let item = try decodeItem(in: conflict.request)
      guard item.day == total.day else { throw MusicError.invalid }
      let original = MusicDay(day: item.day, offset: item.offsetMinutes, values: item.values)
      if (conflict.later.last ?? original) != total { held?[total.day]?.later.append(total) }
      return
    }
    guard previous(total.day) != total else { return }
    let revision = (saved[total.day]?.revision ?? 0) + 1
    let aggregate = Batch.Aggregate(
      family: "music", day: total.day, offsetMinutes: total.offset,
      revision: revision, coverage: "partial", values: total.values)
    pending = try request(aggregate, at: uploadCursor)
  }

  private func request(_ item: Batch.Aggregate, at position: Int) throws -> Data {
    try JSONEncoder().encode(Batch(accountID: grant.account, cursor: position, aggregates: [item]))
  }

  private func decodeItem(in data: Data, at position: Int? = nil) throws -> Batch.Aggregate {
    let batch = try JSONDecoder().decode(Batch.self, from: data)
    guard batch.accountID == grant.account, position == nil || batch.cursor == position,
      batch.aggregates.count == 1, let item = batch.aggregates.first, item.family == "music",
      item.revision == (saved[item.day]?.revision ?? 0) + 1
    else { throw MusicError.invalid }
    return item
  }

  func next(for active: Grant, now: Date = Date()) throws -> Data {
    guard grant == active else { throw MusicError.unpaired }
    guard stopped == nil else { throw MusicError.paused }
    guard let pending else { throw MusicError.unavailable }
    _ = try decodeItem(in: pending, at: uploadCursor)
    // A remaining wait longer than the original delay indicates a clock rollback.
    if let retryAfter, retryAfter > now, retryAfter.timeIntervalSince(now) <= Self.retryDelay {
      throw MusicError.retry
    }
    return pending
  }

  mutating func receive(status: Int, receipt: Int?, now: Date = Date()) throws {
    guard let pending, stopped == nil else { throw MusicError.paused }
    if [400, 401, 403, 409].contains(status) {
      stopped = status
    } else if status == 200, let receipt, receipt == uploadCursor + 1 {
      let item = try decodeItem(in: pending, at: uploadCursor)
      let total = MusicDay(day: item.day, offset: item.offsetMinutes, values: item.values)
      saved[item.day] = Saved(total: total, revision: item.revision)
      cursor = receipt
      selectedCursor = nil
      self.pending = nil
      retryAfter = nil
    } else {
      retryAfter = now.addingTimeInterval(Self.retryDelay)
    }
  }

  private func accepts(_ position: Int) -> Bool {
    position == cursor || position == cursor + 1
  }

  mutating func recover(serverCursor: Int, confirm: (Batch.Aggregate) throws -> Void) throws {
    guard stopped == 409, let pending, accepts(serverCursor) else { throw MusicError.paused }
    let item = try decodeItem(in: pending, at: uploadCursor)
    guard held?[item.day] == nil else { throw MusicError.invalid }
    try confirm(item)
    if held == nil { held = [:] }
    held?[item.day] = Conflict(request: pending, usedManualCursor: selectedCursor != nil)
    selectedCursor = serverCursor
    self.pending = nil
    stopped = nil
    retryAfter = nil
  }

  mutating func review(
    serverCursor: Int, retry day: String? = nil,
    confirm: (Batch.Aggregate?) throws -> Void
  ) throws {
    guard stopped == nil, pending == nil, !conflicts.isEmpty, accepts(serverCursor)
    else { throw MusicError.paused }
    if let day {
      guard let conflict = held?[day], conflict.usedManualCursor == true,
        saved[day] == nil, conflict.later.isEmpty
      else { throw MusicError.paused }
      let item = try decodeItem(in: conflict.request)
      guard item.day == day else { throw MusicError.invalid }
      try confirm(item)
      // Pin only the explicitly reviewed day and preserve its original revision.
      pending = try request(item, at: serverCursor)
      held?.removeValue(forKey: day)
    } else {
      try confirm(nil)
    }
    selectedCursor = serverCursor
  }
}
