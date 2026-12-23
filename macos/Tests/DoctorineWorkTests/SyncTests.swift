import AppKit
import Foundation
import Testing

@testable import DoctorineSync
@testable import DoctorineWork

private let now = Date(timeIntervalSince1970: 0)

private func device(_ account: Int = 1, revision: Int = 2) throws -> Pairing {
  let grant = try Grant(
    account: account, client: 3, workRevision: revision, origin: "https://example.invalid")
  return try Pairing(grant: grant, token: "dsync_" + String(repeating: "a", count: 43))
}

private func queue(_ device: Pairing) -> Queue {
  var state = Queue(grant: device.grant)
  var calendar = Calendar(identifier: .gregorian)
  calendar.timeZone = .gmt
  for time in [now, now.addingTimeInterval(86400)] {
    let day = Day(start: time, calendar: calendar)
    state.days[day.day] = day
  }
  return state
}

@Test func exactRetryAfterRestart() throws {
  let pairing = try device()
  var q = queue(pairing)
  let request = try #require(try q.prepare(for: pairing.grant, now: now))
  let batch = try JSONDecoder().decode(Batch.self, from: request)
  #expect(batch.accountID == 1)
  #expect(batch.cursor == 0)
  #expect(batch.aggregates.count == 1)
  let item = try #require(batch.aggregates.first)
  #expect(item.family == "work")
  #expect(item.day == "1970-01-01")
  #expect(item.coverage == "partial")
  #expect(item.revision == 1)
  let json = String(decoding: request, as: UTF8.self)
  #expect(json.contains("\"account_id\":1"))
  #expect(json.contains("\"offset_minutes\":0"))
  #expect(!json.contains(pairing.token))
  #expect(!json.contains("origin"))
  #expect(!json.contains("process"))
  #expect(!json.contains("bundle"))
  try q.receive(request, status: 0, receipt: nil, now: now)
  #expect(q.cursor == 0)
  #expect(try q.prepare(for: pairing.grant, now: now) == nil)

  var restored = try pairing.open(pairing.seal(q))
  restored.days[item.day]?.values["coding_seconds"] = 0
  let later = now.addingTimeInterval(15)
  #expect(try restored.prepare(for: pairing.grant, now: later) == request)
  try restored.receive(request, status: 200, receipt: 1, now: later)
  #expect(restored.cursor == 1)
  #expect(restored.pending == nil)
  #expect(restored.days[item.day]?.dirty == true)
  #expect(throws: ClientError.self) {
    try restored.receive(request, status: 200, receipt: 1, now: later)
  }
  let next = try #require(try restored.prepare(for: pairing.grant, now: later))
  let correction = try JSONDecoder().decode(Batch.self, from: next)
  #expect(correction.cursor == 1)
  #expect(correction.aggregates.first?.revision == 2)
  try restored.receive(next, status: 200, receipt: 2, now: later)
  #expect(restored.days[item.day]?.dirty == false)
  #expect(try restored.prepare(for: pairing.grant, now: later) != nil)
  #expect(restored.pendingDay == "1970-01-02")
}

@Test func consentAndOwnerIsolation() throws {
  let pairing = try device()
  var q = queue(pairing)
  for replacement in try [device(2), device(revision: 4), device()] {
    #expect(throws: ClientError.self) { try q.prepare(for: replacement.grant, now: now) }
    #expect(throws: ClientError.self) { try replacement.seal(q) }
    #expect(throws: (any Error).self) { try replacement.open(pairing.seal(q)) }
  }
  for origin in [
    "http://example.invalid", "https://a@example.invalid", "https://example.invalid/?q=1",
    "https://example.invalid/other", "https://example.invalid/#hash",
  ] {
    #expect(throws: ClientError.self) {
      try Grant(account: 1, client: 3, workRevision: 2, origin: origin)
    }
  }
  #expect(throws: ClientError.self) { try Pairing(grant: pairing.grant, token: "personal-token") }
}

@Test(arguments: [400, 401, 403, 409])
func terminalRefusal(_ code: Int) throws {
  let pairing = try device()
  var q = queue(pairing)
  let request = try #require(try q.prepare(for: pairing.grant, now: now))
  try q.receive(request, status: code, receipt: nil, now: now)
  var restored = try pairing.open(pairing.seal(q))
  #expect(restored.pending == request)
  #expect(restored.cursor == 0)
  #expect(try restored.prepare(for: pairing.grant, now: .distantFuture) == nil)
  #expect(throws: ClientError.self) { try restored.resolve(confirmedCursor: 2) }
  if code == 409 {
    try restored.resolve(confirmedCursor: 0)
    #expect(restored.conflicts == ["1970-01-01"])
    #expect(try restored.prepare(for: pairing.grant, now: now) != nil)
    #expect(restored.pendingDay == "1970-01-02")
  } else {
    #expect(throws: ClientError.self) { try restored.resolve(confirmedCursor: 0) }
    #expect(throws: ClientError.self) { try restored.resolve(confirmedCursor: 1) }
  }
}

@Test func conflictAfterLostReceipt() throws {
  let pairing = try device()
  var q = queue(pairing)
  let request = try #require(try q.prepare(for: pairing.grant, now: now))
  try q.receive(request, status: 0, receipt: nil, now: now)
  let later = now.addingTimeInterval(15)
  #expect(try q.prepare(for: pairing.grant, now: later) == request)
  try q.receive(request, status: 409, receipt: nil, now: later)
  #expect(q.cursor == 0)
  try q.resolve(confirmedCursor: 1)
  var restored = try pairing.open(pairing.seal(q))
  #expect(restored.conflicts == ["1970-01-01"])
  #expect(restored.days["1970-01-01"]?.dirty == true)
  let next = try #require(try restored.prepare(for: pairing.grant, now: later))
  let batch = try JSONDecoder().decode(Batch.self, from: next)
  #expect(batch.cursor == 1)
  #expect(batch.aggregates.first?.day == "1970-01-02")
  #expect(batch.aggregates.first?.revision == 1)
  try restored.receive(next, status: 200, receipt: 2, now: later)
  #expect(try restored.prepare(for: pairing.grant, now: later) == nil)
}

// A high typo (server 0) and a stale value after a lost receipt (server 1)
// both produce a cursor conflict on a different, never-stored day.
@Test(arguments: [0, 1])
func recoverMistakenCursor(_ server: Int) throws {
  let pairing = try device()
  var q = queue(pairing)
  let original = "1970-01-01"
  let unrelated = "1970-01-02"
  let wrong = 1 - server
  let first = try #require(try q.prepare(for: pairing.grant, now: now))
  if server == 1 {
    try q.receive(first, status: 0, receipt: nil, now: now)
    #expect(try q.prepare(for: pairing.grant, now: q.retryAfter) == first)
  }
  let later = now.addingTimeInterval(60)
  try q.receive(first, status: 409, receipt: nil, now: later)
  #expect(q.cursor == 0 && q.uploadCursor == 0)
  try q.resolve(confirmedCursor: wrong)
  q.days[original]?.values["active_seconds"] = 120
  q = try pairing.open(pairing.seal(q))
  #expect(q.cursor == 0 && q.uploadCursor == wrong)
  #expect(!q.acceptsCursor(2))
  var correction = q
  try correction.reviewHeldDays(confirmedCursor: server)
  #expect(correction.uploadCursor == server)
  #expect(correction.conflicts == [original])

  let rejected = try #require(try q.prepare(for: pairing.grant, now: later))
  #expect(q.pendingDay == unrelated)
  #expect(try JSONDecoder().decode(Batch.self, from: rejected).cursor == wrong)
  try q.receive(rejected, status: 409, receipt: nil, now: later)
  q = try pairing.open(pairing.seal(q))
  #expect(q.cursor == 0 && q.uploadCursor == wrong)
  #expect(throws: ClientError.self) { try q.resolve(confirmedCursor: 2) }
  #expect(try q.prepare(for: pairing.grant, now: .distantFuture) == nil)
  try q.resolve(confirmedCursor: server)
  #expect(q.conflicts == [original, unrelated])
  #expect(try q.prepare(for: pairing.grant, now: later) == nil)
  for invalid in [-1, 2] {
    #expect(throws: ClientError.self) {
      try q.reviewHeldDays(confirmedCursor: invalid, retry: unrelated)
    }
  }
  try q.reviewHeldDays(confirmedCursor: server, retry: unrelated)
  q = try pairing.open(pairing.seal(q))
  #expect(throws: ClientError.self) {
    try q.reviewHeldDays(confirmedCursor: server, retry: original)
  }
  let retry = try #require(try q.prepare(for: pairing.grant, now: later))
  let batch = try JSONDecoder().decode(Batch.self, from: retry)
  #expect(batch.cursor == server)
  #expect(batch.aggregates.map(\.day) == [unrelated])
  #expect(batch.aggregates.first?.revision == 1)
  for code in [401, 403] {
    var denied = q
    try denied.receive(retry, status: code, receipt: nil, now: later)
    denied = try pairing.open(pairing.seal(denied))
    #expect(throws: ClientError.self) { try denied.resolve(confirmedCursor: server) }
    #expect(throws: ClientError.self) {
      try denied.reviewHeldDays(confirmedCursor: server, retry: original)
    }
    #expect(try denied.prepare(for: pairing.grant, now: .distantFuture) == nil)
  }
  try q.receive(retry, status: 0, receipt: nil, now: later)
  q = try pairing.open(pairing.seal(q))
  #expect(try q.prepare(for: pairing.grant, now: q.retryAfter) == retry)
  try q.receive(retry, status: 200, receipt: server + 1, now: q.retryAfter)
  q = try pairing.open(pairing.seal(q))
  #expect(q.cursor == server + 1 && q.selectedCursor == nil)
  #expect(!q.acceptsCursor(0))
  #expect(q.days[unrelated]?.revision == 1)
  #expect(q.days[unrelated]?.dirty == false)
  #expect(q.conflicts == [original])
  #expect(q.days[original]?.dirty == true)
  #expect(q.days[original]?.values["active_seconds"] == 120)
  #expect(throws: ClientError.self) {
    try q.reviewHeldDays(confirmedCursor: server + 1, retry: unrelated)
  }
  #expect(try q.prepare(for: pairing.grant, now: .distantFuture) == nil)
}

@Test func proxyRequiresExplicitReviewBeforeReplay() throws {
  let pairing = try device()
  var q = queue(pairing)
  let request = try #require(try q.prepare(for: pairing.grant, now: now))
  let proxy = Data("Device sync requires HTTPS".utf8)
  #expect(Upload.requiresHTTPS(status: 403, data: proxy))
  #expect(!Upload.requiresHTTPS(status: 401, data: proxy))
  #expect(!Upload.requiresHTTPS(status: 403, data: Data(#"{"detail":"Consent required"}"#.utf8)))
  try q.receive(request, status: 403, receipt: nil, requiresHTTPS: true, now: now)
  var restored = try pairing.open(pairing.seal(q))
  #expect(try restored.prepare(for: pairing.grant, now: .distantFuture) == nil)
  #expect(throws: ClientError.self) { try restored.resolve(confirmedCursor: 2) }
  try restored.resolve(confirmedCursor: 1)
  #expect(restored.cursor == 0)
  #expect(try restored.prepare(for: pairing.grant, now: now) == request)
  try restored.receive(request, status: 403, receipt: nil, now: now)
  #expect(throws: ClientError.self) { try restored.resolve(confirmedCursor: 0) }
}

@Test func correctedClockDoesNotStrandPendingBytes() throws {
  let pairing = try device()
  var q = queue(pairing)
  let request = try #require(try q.prepare(for: pairing.grant, now: now))
  try q.receive(request, status: 404, receipt: nil, now: now.addingTimeInterval(86400))
  var restored = try pairing.open(pairing.seal(q))
  #expect(try restored.prepare(for: pairing.grant, now: now) == request)
}

@Test func lostReceiptAndBackoff() throws {
  let pairing = try device()
  var q = queue(pairing)
  let request = try #require(try q.prepare(for: pairing.grant, now: now))
  for code in [301, 302, 307, 404, 500, 503, 429, 200] {
    let attempt = q.retryAfter == .distantPast ? now : q.retryAfter
    let delay = q.delay
    try q.receive(request, status: code, receipt: 42, now: attempt)
    #expect(q.cursor == 0)
    #expect(q.retryAfter.timeIntervalSince(attempt) == Double(delay))
    #expect(try q.prepare(for: pairing.grant, now: attempt) == nil)
    #expect(try q.prepare(for: pairing.grant, now: q.retryAfter) == request)
  }
}

@Test func isolatedStorageAndWipe() throws {
  let directory = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
  defer { try? FileManager.default.removeItem(at: directory) }
  let storage = try Storage(directory: directory)
  #expect(throws: ClientError.self) { try Storage(directory: directory) }
  let pairing = try device()
  var q = queue(pairing)
  let body = try #require(try q.prepare(for: pairing.grant, now: now))
  try storage.save(q, using: pairing)
  #expect(try storage.load(using: pairing).pending == body)
  #expect(throws: (any Error).self) { try storage.load(using: device(2)) }
  try storage.remove()
  #expect(!storage.exists)
}

private final class FakeKeychain: PairingStore {
  var saved: Pairing?
  var locked = false

  func add(_ pairing: Pairing) throws { saved = pairing }
  func read() throws -> Pairing {
    guard !locked, let saved else { throw ClientError.unavailable }
    return saved
  }
  func remove() throws { saved = nil }
}

@Test @MainActor func pausedRecoveryRequiresOriginalPairing() throws {
  let directory = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
  defer { try? FileManager.default.removeItem(at: directory) }
  let storage = try Storage(directory: directory)
  let pairing = try device()
  let keychain = FakeKeychain()
  keychain.saved = pairing
  var q = queue(pairing)
  let request = try #require(try q.prepare(for: pairing.grant, now: now))
  try q.receive(request, status: 409, receipt: nil, now: now)
  try storage.save(q, using: pairing)
  let agent = Agent(storage: storage, keychain: keychain)
  agent.restore()
  agent.resolve(cursor: "1")
  let restored = Agent(storage: storage, keychain: keychain)
  restored.restore()
  #expect(restored.queue?.uploadCursor == 1)
  let day = "1970-01-01"
  keychain.saved = try device(revision: 3)
  restored.resolve(cursor: "0", retry: day)
  #expect(restored.queue?.conflicts == [day])
  #expect(try storage.load(using: pairing).uploadCursor == 1)
  keychain.saved = pairing
  restored.resolve(cursor: "0")
  #expect(try storage.load(using: pairing).uploadCursor == 0)
  restored.resolve(cursor: "0", retry: day)
  #expect(try storage.load(using: pairing).pendingDay == day)
  #expect(!restored.running)
}

@Test @MainActor func optInAndKeychainRefusal() throws {
  let directory = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
  defer { try? FileManager.default.removeItem(at: directory) }
  let storage = try Storage(directory: directory)
  let keychain = FakeKeychain()
  let agent = Agent(storage: storage, keychain: keychain)
  #expect(!agent.running)
  #expect(agent.selected.isEmpty)
  agent.pair(
    account: "1", client: "3", revision: "2", origin: "https://example.invalid",
    token: try device().token)
  #expect(agent.queue != nil)
  agent.start()
  #expect(!agent.running)
  agent.selected = [.coding]
  keychain.locked = true
  agent.start()
  #expect(!agent.running)
  #expect(agent.queue?.days.isEmpty == true)
  keychain.locked = false
  keychain.saved = try device(2)
  agent.start()
  #expect(!agent.running)
  #expect(storage.exists)
  agent.wipe()
  #expect(!storage.exists)
  #expect(keychain.saved == nil)
  #expect(agent.queue == nil)
}

@Test @MainActor func pauseNotificationsStopBeforeAnySample() throws {
  let directory = FileManager.default.temporaryDirectory.appending(path: UUID().uuidString)
  defer { try? FileManager.default.removeItem(at: directory) }
  let keychain = FakeKeychain()
  let agent = Agent(storage: try Storage(directory: directory), keychain: keychain)
  agent.pair(
    account: "1", client: "3", revision: "2", origin: "https://example.invalid",
    token: try device().token)
  agent.selected = [.coding]
  let workspace = NotificationCenter()
  let locks = NotificationCenter()
  for (center, name) in [
    (workspace, NSWorkspace.willSleepNotification),
    (workspace, NSWorkspace.screensDidSleepNotification),
    (workspace, NSWorkspace.sessionDidResignActiveNotification),
    (locks, Notification.Name("com.apple.screenIsLocked")),
  ] {
    // Post synchronously on the main actor before the loop can ever run.
    agent.start(workspace: workspace, distributed: locks)
    defer { agent.pause() }
    #expect(agent.running)
    center.post(name: name, object: nil)
    #expect(!agent.running)
    #expect(agent.queue?.days.isEmpty == true)
  }
}

@Test func uploadRequestAndReceipt() throws {
  let pairing = try device()
  let site = try #require(Upload.origin("https://example.invalid/"))
  var q = queue(pairing)
  let body = try #require(try q.prepare(for: pairing.grant, now: now))
  let request = try #require(Upload.request(body, origin: site, token: pairing.token))
  #expect(request.url?.absoluteString == "https://example.invalid/api/sync/v1")
  #expect(request.httpMethod == "POST")
  #expect(request.httpBody == body)
  #expect(request.value(forHTTPHeaderField: "Content-Type") == "application/json")
  #expect(request.value(forHTTPHeaderField: "Authorization") == "Bearer " + pairing.token)
  #expect(request.value(forHTTPHeaderField: "Cookie") == nil)
  #expect(Upload.request(body, origin: site, token: "personal-token") == nil)
  #expect(Upload.request(body, origin: site.appending(path: "other"), token: pairing.token) == nil)

  let receipt = Data(#"{"cursor":1}"#.utf8)
  #expect(Upload.receipt(status: 200, data: receipt) == 1)
  #expect(Upload.receipt(status: 403, data: receipt) == nil)
  #expect(Upload.receipt(status: 200, data: Data()) == nil)
}
