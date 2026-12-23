import DoctorineSync
import Foundation

struct Outbox: Codable {
  private static let retryDelay: TimeInterval = 30

  enum Review: String {
    case retry, hold
  }

  struct Conflict: Codable {
    let original: Batch.Aggregate
    var local: DayTotal
  }

  struct Pending: Codable {
    let body: Data
    var attempted = false
    var retryAfter: Date?
    var rejection: Int?
  }

  let origin: URL
  let account: Int
  let client: Int
  let consent: Int
  let expires: Date
  // Only a matching receipt moves this anchor. Manual choices must be reversible.
  private(set) var cursor = 0
  private(set) var selectedCursor: Int?
  var uploadCursor: Int { selectedCursor ?? cursor }
  private(set) var latest: [String: Batch.Aggregate] = [:]
  private(set) var held: [String: Conflict]?
  private(set) var pending: Pending?

  func checkAccess(now: Date) throws {
    guard expires > now, pending?.rejection == nil else { throw CalendarFailure.unauthorized }
  }

  @discardableResult
  mutating func enqueue(_ days: [DayTotal], now: Date) throws -> Bool {
    try checkAccess(now: now)
    guard pending == nil, !days.isEmpty, days.count <= 31,
      Set(days.map(\.day)).count == days.count
    else { throw CalendarFailure.conflict }
    var changes: [Batch.Aggregate] = []
    var localEdits = false
    for day in days {
      if let conflict = held?[day.day] {
        if conflict.local != day {
          held?[day.day]?.local = day
          localEdits = true
        }
        continue
      }
      let previous = latest[day.day]
      if previous?.values == day.values && previous?.offsetMinutes == day.offset { continue }
      changes.append(
        Batch.Aggregate(
          family: "calendar", day: day.day, offsetMinutes: day.offset,
          revision: (previous?.revision ?? 0) + 1, coverage: "complete", values: day.values
        ))
    }
    guard !changes.isEmpty else { return localEdits }
    let batch = Batch(accountID: account, cursor: uploadCursor, aggregates: changes)
    pending = Pending(body: try JSONEncoder().encode(batch))
    return true
  }

  mutating func upload(
    now: Date, persist: (Outbox) throws -> Void,
    send: (Data, URL) async -> (status: Int, receipt: Int?)
  ) async throws {
    try checkAccess(now: now)
    guard var request = pending else { throw CalendarFailure.conflict }
    // A longer remaining delay means the wall clock moved backwards.
    if let deadline = request.retryAfter, deadline > now,
      deadline.timeIntervalSince(now) <= Self.retryDelay
    {
      throw CalendarFailure.conflict
    }
    let batch = try JSONDecoder().decode(Batch.self, from: request.body)
    guard batch.accountID == account, batch.cursor == uploadCursor else {
      throw CalendarFailure.conflict
    }
    request.attempted = true
    request.retryAfter = now.addingTimeInterval(Self.retryDelay)
    pending = request
    try persist(self)
    let result = await send(request.body, origin)
    if result.status == 200 && result.receipt == batch.cursor + 1 {
      let local = batch.aggregates.compactMap { held?[$0.day]?.local }
      for row in batch.aggregates {
        latest[row.day] = row
        held?[row.day] = nil
      }
      cursor = batch.cursor + 1
      selectedCursor = nil
      pending = nil
      // Only a receipt makes a later local edit eligible for the next revision.
      if !local.isEmpty { try enqueue(local, now: now) }
    } else if [400, 401, 403, 409].contains(result.status) {
      pending?.rejection = result.status
    }
    try persist(self)
  }

  func recoveryRows(confirmedCursor: Int, now: Date) throws -> [Batch.Aggregate] {
    guard expires > now, let request = pending, request.attempted, request.rejection == 409,
      confirmedCursor == cursor || confirmedCursor == cursor + 1
    else { throw CalendarFailure.conflict }
    let batch = try JSONDecoder().decode(Batch.self, from: request.body)
    guard batch.accountID == account, batch.cursor == uploadCursor, !batch.aggregates.isEmpty else {
      throw CalendarFailure.conflict
    }
    return batch.aggregates
  }

  mutating func recover(confirmedCursor: Int, review: [String: Review], now: Date) throws {
    let rows = try recoveryRows(confirmedCursor: confirmedCursor, now: now)
    guard review.count == rows.count, rows.allSatisfy({ review[$0.day] != nil }),
      confirmedCursor == uploadCursor || !review.values.contains(.retry)
    else { throw CalendarFailure.conflict }

    let retries = rows.filter { review[$0.day] == .retry }
    let batch = Batch(accountID: account, cursor: confirmedCursor, aggregates: retries)
    let remaining = retries.isEmpty ? nil : try Pending(body: JSONEncoder().encode(batch))
    for row in rows {
      if review[row.day] == .hold && held?[row.day] == nil {
        if held == nil { held = [:] }
        held?[row.day] = Conflict(
          original: row,
          local: DayTotal(day: row.day, offset: row.offsetMinutes, values: row.values))
      }
    }
    pending = remaining
    selectedCursor = confirmedCursor
  }

  mutating func correct(confirmedCursor: Int, retry day: String?, now: Date) throws {
    try checkAccess(now: now)
    guard pending == nil, selectedCursor != nil || held?.isEmpty == false,
      confirmedCursor == cursor || confirmedCursor == cursor + 1
    else { throw CalendarFailure.conflict }
    if let day {
      guard let conflict = held?[day] else { throw CalendarFailure.conflict }
      let batch = Batch(
        accountID: account, cursor: confirmedCursor, aggregates: [conflict.original])
      // Retain both versions until this specific day gets a receipt.
      pending = Pending(body: try JSONEncoder().encode(batch))
    }
    selectedCursor = confirmedCursor
  }

  mutating func discard(confirmedCursor: Int?) throws {
    guard let request = pending else { throw CalendarFailure.conflict }
    if request.attempted {
      guard request.rejection == 400, confirmedCursor == uploadCursor else {
        throw CalendarFailure.conflict
      }
    }
    pending = nil
  }
}
