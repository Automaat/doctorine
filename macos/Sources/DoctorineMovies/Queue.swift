import DoctorineSync
import Foundation

struct Pairing: Codable {
  let id: UUID
  let config: Configuration
  let owner: String
}

struct Queue: Codable {
  private static let retryDelay: TimeInterval = 60

  enum PendingStop: String, Codable {
    case conflict, rejected
  }

  private struct Rejection: Codable {
    let item: Batch.Aggregate
    let usedManualCursor: Bool
  }

  let pairingID: UUID
  let account, client, consent: Int
  let purpose: String
  var days: [String: Day] = [:]
  // Only a matching receipt moves the trusted cursor. A manual selection is reversible.
  private(set) var cursor = 0
  private(set) var selectedCursor: Int?
  private var uploadCursor: Int { selectedCursor ?? cursor }
  var pending: Data?
  private(set) var pendingStop: PendingStop?
  var paused = false
  var conflicts: Set<String> = []
  // Legacy holds have only a day key. They stay local without the rejected snapshot.
  private var rejections: [String: Rejection]?
  var retryAfter: Date?

  init(_ pairing: Pairing) {
    purpose = "movies"
    pairingID = pairing.id
    account = pairing.config.account
    client = pairing.config.client
    consent = pairing.config.consent
  }

  func check(_ pairing: Pairing) throws {
    guard pairingID == pairing.id, account == pairing.config.account,
      client == pairing.config.client, consent == pairing.config.consent, purpose == "movies",
      !paused
    else { throw MovieError.paused }
  }

  func preview() throws -> String {
    func count(_ value: Int) -> String {
      value == 1 ? "1 observed playback" : "\(value) observed playbacks"
    }
    var lines: [String] = []
    if paused { lines.append("Disconnected. Review and remove local data.") }
    if let selectedCursor {
      lines.append("Last receipt cursor \(cursor) · selected cursor \(selectedCursor)")
    }
    if let pending {
      let batch = try JSONDecoder().decode(Batch.self, from: pending)
      let label: String
      switch pendingStop {
      case .conflict: label = "Conflict"
      case .rejected: label = "Rejected"
      case nil: label = "Unconfirmed"
      }
      for item in batch.aggregates {
        lines.append(
          "\(label) \(item.day) · \(count(item.values["movies"] ?? 0)) · \(item.values["watching_seconds"] ?? 0) s · partial"
        )
      }
    }
    for key in days.keys.sorted() {
      guard let day = days[key] else { continue }
      let state: String
      if conflicts.contains(key) {
        state = retryCandidate(key) == nil ? "held locally" : "held for review"
      } else {
        state = day.dirty ? "queued" : "sent"
      }
      lines.append(
        "\(key) · \(count(day.observedPlaybacks)) · \(day.seconds) s · partial · \(state)")
    }
    return lines.isEmpty ? "No observed playback." : lines.joined(separator: "\n")
  }

  private func request(for key: String, day: Day, at position: Int) throws -> Data {
    let item = Batch.Aggregate(
      family: purpose, day: key, offsetMinutes: day.offset, revision: day.revision + 1,
      coverage: "partial", values: day.values)
    return try JSONEncoder().encode(
      Batch(accountID: account, cursor: position, aggregates: [item]))
  }

  // A saved request is immutable even when later observations change its day.
  mutating func sync(
    _ pairing: Pairing, now: Date, save: (Queue) throws -> Void,
    send: (Data, URL, String) async -> (status: Int, receipt: Int?)
  ) async throws -> Bool {
    try check(pairing)
    if pendingStop == .conflict { throw MovieError.conflict }
    if pendingStop == .rejected { throw MovieError.rejected }
    // A deadline more than one retry interval away predates a clock rollback.
    if let retryAfter, now < retryAfter, retryAfter.timeIntervalSince(now) <= Self.retryDelay {
      throw MovieError.offline
    }
    if pending == nil {
      guard
        let key = days.keys.sorted().first(where: {
          days[$0]?.dirty == true && !conflicts.contains($0)
        }), let day = days[key]
      else { return false }
      pending = try request(for: key, day: day, at: uploadCursor)
    }
    guard let body = pending, let batch = try? JSONDecoder().decode(Batch.self, from: body),
      batch.accountID == account, batch.cursor == uploadCursor, batch.aggregates.count == 1,
      let item = batch.aggregates.first, item.family == purpose, var day = days[item.day],
      item.revision == day.revision + 1
    else { throw MovieError.storage }
    guard !conflicts.contains(item.day) else { throw MovieError.conflict }
    retryAfter = now.addingTimeInterval(Self.retryDelay)
    try save(self)
    let response = await send(body, pairing.config.doctorine, pairing.config.key)
    switch response.status {
    case 200 where response.receipt == batch.cursor + 1:
      cursor = batch.cursor + 1
      selectedCursor = nil
      day.revision = item.revision
      day.dirty = item.values != day.values
      days[item.day] = day
      pending = nil
      retryAfter = nil
      try save(self)
      return true
    case 401, 403:
      paused = true
      try save(self)
      throw MovieError.access
    case 400:
      pendingStop = .rejected
      try save(self)
      throw MovieError.rejected
    case 409:
      // Capture the cursor choice before quarantine can select a different one.
      if rejections == nil { rejections = [:] }
      rejections?[item.day] = Rejection(item: item, usedManualCursor: selectedCursor != nil)
      pendingStop = .conflict
      try save(self)
      throw MovieError.conflict
    default:
      throw MovieError.offline
    }
  }

  private func accepts(_ position: Int) -> Bool {
    position == cursor || position == cursor + 1
  }

  mutating func quarantine(confirmedCursor: Int) throws {
    guard !paused, pendingStop == .conflict, accepts(confirmedCursor), let pending,
      let item = try JSONDecoder().decode(Batch.self, from: pending).aggregates.first,
      item.family == purpose, days[item.day] != nil
    else { throw MovieError.conflict }
    conflicts.insert(item.day)
    selectedCursor = confirmedCursor
    self.pending = nil
    pendingStop = nil
    retryAfter = nil
  }

  private func retryCandidate(_ key: String) -> Batch.Aggregate? {
    guard conflicts.contains(key), let rejection = rejections?[key], rejection.usedManualCursor,
      let day = days[key], day.dirty, day.revision == 0
    else { return nil }
    let item = rejection.item
    guard item.family == purpose, item.day == key, item.revision == 1, item.coverage == "partial",
      item.offsetMinutes == day.offset, item.values == day.values
    else { return nil }
    return item
  }

  mutating func review(
    confirmedCursor: Int, retry key: String? = nil,
    confirm: (Batch.Aggregate) throws -> Bool = { _ in false }
  ) throws {
    guard !paused, pending == nil, pendingStop == nil, !conflicts.isEmpty,
      accepts(confirmedCursor)
    else { throw MovieError.conflict }
    if let key {
      guard let item = retryCandidate(key), try confirm(item) else {
        throw MovieError.conflict
      }
      pending = try JSONEncoder().encode(
        Batch(accountID: account, cursor: confirmedCursor, aggregates: [item]))
      conflicts.remove(key)
      rejections?.removeValue(forKey: key)
    }
    selectedCursor = confirmedCursor
  }
}
