import DoctorineSync
import Foundation

enum ClientError: Error {
  case invalidPairing, unavailable, mismatch
}

struct Grant: Codable, Equatable {
  let account: Int
  let client: Int
  let workRevision: Int
  let origin: URL
  let installation: UUID

  init(account: Int, client: Int, workRevision: Int, origin: String) throws {
    guard account > 0, client > 0, workRevision > 0,
      let url = Upload.origin(origin)
    else { throw ClientError.invalidPairing }
    self.account = account
    self.client = client
    self.workRevision = workRevision
    self.origin = url
    self.installation = UUID()
  }
}

enum Stop: String, Codable {
  case denied = "Authorization ended. Revoke in Doctorine and wipe this Mac."
  case proxy =
    "HTTPS forwarding failed. Verify the proxy, original work grant and cursor in Doctorine before retrying."
  case conflict = "Conflict. Compare the cursor and this day in Doctorine."
  case rejected = "Request rejected. Review settings before wiping this Mac."
}

// One grant owns the entire queue, including the immutable in-flight request.
struct Queue: Codable {
  let grant: Grant
  var days: [String: Day] = [:]
  // Only a receipt moves this anchor. Manual choices must remain reversible.
  private(set) var cursor = 0
  private(set) var selectedCursor: Int?
  var uploadCursor: Int { selectedCursor ?? cursor }
  var pending: Data?
  var stop: Stop?
  var conflicts: Set<String> = []
  var retryAfter = Date.distantPast
  private(set) var delay = 15

  var pendingDay: String? {
    guard let pending else { return nil }
    return try? JSONDecoder().decode(Batch.self, from: pending).aggregates.first?.day
  }

  var canReviewHeldDays: Bool {
    stop == nil && pending == nil && !conflicts.isEmpty
  }

  mutating func prepare(for owner: Grant, now: Date) throws -> Data? {
    guard grant == owner else { throw ClientError.mismatch }
    // A clock correction can put a saved deadline beyond any possible backoff.
    guard stop == nil, now >= retryAfter || retryAfter.timeIntervalSince(now) > 900 else {
      return nil
    }
    if let pending { return pending }
    guard
      let day = days.values.filter({ $0.dirty && !conflicts.contains($0.day) })
        .min(by: { $0.day < $1.day })
    else { return nil }
    pending = try request(for: day, at: uploadCursor)
    return pending
  }

  private func request(for day: Day, at position: Int) throws -> Data {
    let record = Batch.Aggregate(
      family: "work", day: day.day, offsetMinutes: day.offsetMinutes,
      revision: day.revision + 1, coverage: "partial", values: day.values)
    let batch = Batch(accountID: grant.account, cursor: position, aggregates: [record])
    return try JSONEncoder().encode(batch)
  }

  mutating func receive(
    _ request: Data, status: Int, receipt: Int?, requiresHTTPS: Bool = false, now: Date
  ) throws {
    guard request == pending, stop == nil else { throw ClientError.mismatch }
    switch status {
    case 200 where receipt == uploadCursor + 1:
      let batch = try JSONDecoder().decode(Batch.self, from: request)
      guard let item = batch.aggregates.first, var day = days[item.day],
        batch.cursor == uploadCursor, batch.accountID == grant.account,
        item.revision == day.revision + 1
      else { throw ClientError.mismatch }
      day.revision = item.revision
      day.dirty = day.values != item.values
      days[item.day] = day
      cursor = batch.cursor + 1
      selectedCursor = nil
      pending = nil
      retryAfter = .distantPast
      delay = 15
    case 403 where requiresHTTPS: stop = .proxy
    case 401, 403: stop = .denied
    case 409: stop = .conflict
    case 0, 200, 300...399, 404, 408, 429, 500...599:
      retryAfter = now.addingTimeInterval(Double(delay))
      delay = min(delay * 2, 900)
    default: stop = .rejected
    }
  }

  func acceptsCursor(_ confirmed: Int?) -> Bool {
    confirmed == cursor || confirmed == cursor + 1
  }

  mutating func resolve(confirmedCursor: Int) throws {
    guard acceptsCursor(confirmedCursor), let day = pendingDay
    else { throw ClientError.mismatch }
    switch stop {
    case .conflict:
      // An owner correction can invalidate a committed batch whose receipt was lost.
      conflicts.insert(day)
      pending = nil
      selectedCursor = confirmedCursor
    case .proxy:
      // Even if the server is one ahead, only replay can acknowledge the pending bytes.
      break
    default: throw ClientError.mismatch
    }
    stop = nil
  }

  mutating func reviewHeldDays(confirmedCursor: Int, retry dayID: String? = nil) throws {
    guard canReviewHeldDays, acceptsCursor(confirmedCursor) else { throw ClientError.mismatch }
    if let dayID {
      guard conflicts.contains(dayID), let day = days[dayID], day.dirty else {
        throw ClientError.mismatch
      }
      // Pin this day before resuming so a retry cannot release a different conflict.
      pending = try request(for: day, at: confirmedCursor)
      conflicts.remove(dayID)
    }
    selectedCursor = confirmedCursor
  }
}
