import Foundation
import LocalAuthentication

#if canImport(XCTest)
  import XCTest
  @testable import Doctorine

  final class JournalTests: XCTestCase {
    func testRestartAndReplay() throws { try Scenarios.restart() }
    func testIsolationAndErasure() throws { try Scenarios.isolation() }
    func testConflictsAndRevocation() throws { try Scenarios.conflicts() }
    func testInputsAndDays() throws { try Scenarios.inputs() }
    @MainActor func testLockAndAccountSwitch() async throws { try await Scenarios.lifecycle() }
    @MainActor func testLateReceiptAfterErasure() async throws { try await Scenarios.lateReceipt() }
  }
#else
  @main
  struct LocalTests {
    static func main() async throws {
      try Scenarios.restart()
      try Scenarios.isolation()
      try Scenarios.conflicts()
      try Scenarios.inputs()
      try await Scenarios.lifecycle()
      try await Scenarios.lateReceipt()
      print("Six synthetic journal scenarios passed")
    }
  }
#endif

private struct Failure: Error { let line: UInt }

private func check(_ condition: @autoclosure () throws -> Bool, line: UInt = #line) throws {
  guard try condition() else { throw Failure(line: line) }
}

private func rejects<T>(_ action: @autoclosure () throws -> T, line: UInt = #line) throws {
  do { _ = try action() } catch { return }
  throw Failure(line: line)
}

private final class FakeKeys: CredentialStore {
  var saved: Credentials?
  func read(using context: LAContext) throws -> Credentials? { saved }
  func insert(_ credentials: Credentials) throws { saved = credentials }
  func erase() throws { saved = nil }
}

private enum Scenarios {
  static let token = "dsync_" + String(repeating: "a", count: 43)
  static let now = Date(timeIntervalSince1970: 1_767_225_600)
  static let receipt = Data(#"{"cursor":1}"#.utf8)

  static func pairing(_ account: Int32 = 1) throws -> Pairing {
    try Pairing(origin: "https://journal.invalid", account: account, client: 2, journalRevision: 3)
  }

  static func temporaryVault() -> Vault {
    #if canImport(XCTest)
      let root = FileManager.default.temporaryDirectory
    #else
      let root = URL(fileURLWithPath: CommandLine.arguments[0]).deletingLastPathComponent()
    #endif
    return Vault(directory: root.appendingPathComponent(UUID().uuidString))
  }

  static func restart() throws {
    let vault = temporaryVault()
    defer { try? FileManager.default.removeItem(at: vault.directory) }
    let credentials = try Credentials(pairing: pairing(), token: token)
    var journal = Journal(pairing: credentials.pairing)
    let first = try Entry(kind: .checkIn, rating: .energy, score: 4, date: now)
    try journal.save(first)
    try vault.persist(journal, using: credentials)
    journal = try vault.load(credentials)
    guard let body = try journal.prepare(now: now) else { throw Failure(line: #line) }
    let request = Transport.request(for: credentials, body: body)
    try check(request.url?.absoluteString == "https://journal.invalid/api/sync/v1")
    try check(request.httpMethod == "POST" && !request.httpShouldHandleCookies)
    try check(request.value(forHTTPHeaderField: "Authorization") == "Bearer " + token)
    let batch = try JSONSerialization.jsonObject(with: body) as? [String: Any]
    let entry = (batch?["entries"] as? [[String: Any]])?.first
    try check(batch?["cursor"] as? Int == 0 && batch?["account_id"] as? Int == 1)
    try check(entry?["source"] as? String == "device" && entry?["client_id"] as? String == first.id)
    try check(entry?["scores"] as? [String: Int] == ["energy": 4])
    try check(entry?.count == 6 && batch?.count == 3)
    try vault.persist(journal, using: credentials)
    journal = try vault.load(credentials)
    try check(try journal.prepare(now: now) == body)
    let edit = try Entry(kind: .nap, date: now, replacing: first)
    try journal.save(edit)
    try journal.receive(status: 0, body: Data(), now: now)
    try check(try journal.prepare(now: now) == nil)
    try vault.persist(journal, using: credentials)
    journal = try vault.load(credentials)
    let later = now.addingTimeInterval(10)
    try check(try journal.prepare(now: later) == body)
    try journal.receive(status: 200, body: Data(#"{"cursor":7}"#.utf8), now: later)
    try check(journal.cursor == 0 && journal.inFlight == body)
    try check(try journal.prepare(now: later.addingTimeInterval(30)) == body)
    try journal.receive(status: 200, body: receipt, now: later)
    try check(journal.cursor == 1 && journal.pending == [edit] && journal.inFlight == nil)
    try check(journal.history[first.id] == edit && edit.revision == 2 && edit.scores == nil)
    try rejects(try journal.save(edit))
    try vault.persist(journal, using: credentials)
    journal = try vault.load(credentials)
    try check(journal.cursor == 1 && journal.pending == [edit])
    try check(try journal.prepare(now: later) != body)
  }

  static func isolation() throws {
    let vault = temporaryVault()
    defer { try? FileManager.default.removeItem(at: vault.directory) }
    let credentials = try Credentials(pairing: pairing(), token: token)
    let other = try Credentials(pairing: pairing(2), token: token)
    var journal = Journal(pairing: credentials.pairing)
    let entry = try Entry(kind: .meal, date: now)
    try journal.save(entry)
    try vault.persist(journal, using: credentials)
    var encrypted = try Data(contentsOf: vault.file)
    try check(encrypted.range(of: Data(entry.id.utf8)) == nil)
    try check(encrypted.range(of: Data(token.utf8)) == nil)
    try rejects(try vault.load(other))
    try rejects(try vault.persist(journal, using: other))
    try rejects(try vault.load(Credentials(pairing: pairing(), token: token)))
    encrypted[0] ^= 1
    try encrypted.write(to: vault.file)
    try rejects(try vault.load(credentials))
    try vault.erase()
    try check(!vault.exists)
  }

  static func conflicts() throws {
    for status in [400, 401, 403, 409] {
      var journal = try Journal(pairing: pairing())
      let event = try Entry(kind: .nap, date: now)
      let next = try Entry(kind: .caffeine, date: now)
      try journal.save(event)
      try journal.save(Entry(kind: .meal, date: now, replacing: event))
      try journal.save(next)
      _ = try journal.prepare(now: now)
      try journal.receive(status: status, body: Data(), now: now)
      journal = try JSONDecoder().decode(Journal.self, from: JSONEncoder().encode(journal))
      try check(try journal.prepare(now: now) == nil)
      try check(journal.cursor == 0 && journal.pending.count == 3)
      if status == 401 || status == 403 {
        try check(journal.denied)
        try rejects(try journal.save(Entry(kind: .nap, date: now)))
        try rejects(try journal.resolve(.setAside, confirmedCursor: 0))
        try rejects(try journal.resolve(.retry, confirmedCursor: 1))
      } else {
        try rejects(try journal.resolve(.setAside, confirmedCursor: 9))
        try rejects(try journal.resolve(.retry, confirmedCursor: 9))
        try journal.resolve(.setAside, confirmedCursor: 0)
        try check(journal.conflicts == [event.id] && journal.pending == [next])
        try check(try journal.prepare(now: now) != nil)
        try rejects(
          try journal.save(Entry(kind: .meal, date: now, replacing: journal.history[event.id])))
      }
    }
    // A committed before an owner edit invalidated its lost receipt.
    for staleCursor in [false, true] {
      var queue = try Journal(pairing: pairing())
      let a = try Entry(kind: .nap, date: now)
      let b = try Entry(kind: .meal, date: now)
      try queue.save(a)
      try queue.save(b)
      let original = try queue.prepare(now: now)
      try queue.receive(status: 0, body: Data(), now: now)
      try check(try queue.prepare(now: now.addingTimeInterval(10)) == original)
      try queue.receive(status: 409, body: Data(), now: now)
      try queue.resolve(.setAside, confirmedCursor: staleCursor ? 0 : 1)
      if staleCursor {
        _ = try queue.prepare(now: now)
        try queue.receive(status: 409, body: Data(), now: now)
        try queue.resolve(.retry, confirmedCursor: 1)
      }
      try check(queue.conflicts == [a.id] && queue.pending == [b])
      guard let body = try queue.prepare(now: now) else { throw Failure(line: #line) }
      let batch = try JSONSerialization.jsonObject(with: body) as? [String: Any]
      let record = (batch?["entries"] as? [[String: Any]])?.first
      try check(batch?["cursor"] as? Int == 1 && record?["client_id"] as? String == b.id)
      try check(record?["revision"] as? Int == 1)
      try queue.receive(status: 200, body: Data(#"{"cursor":2}"#.utf8), now: now)
      try check(queue.pending.isEmpty && queue.cursor == 2)
      try queue.save(Entry(kind: .meal, date: now, replacing: b))
    }
  }

  static func inputs() throws {
    for invalid in [
      "http://journal.invalid", "https://x@y", "https://x/path", "https://x?q", "https://x#z",
    ] {
      try rejects(try Pairing(origin: invalid, account: 1, client: 2, journalRevision: 3))
    }
    try rejects(try pairing(0))
    try rejects(try Credentials(pairing: pairing(), token: token + "\n"))
    try rejects(try Entry(kind: .checkIn, date: now))
    try rejects(try Entry(kind: .checkIn, rating: .energy, score: 6, date: now))
    try rejects(try Entry(kind: .meal, rating: .energy, score: 1, date: now))
    let zone = TimeZone(secondsFromGMT: 3600)!
    let midnight = now.addingTimeInterval(-3600)
    let before = try Entry(kind: .nap, date: midnight.addingTimeInterval(-1), zone: zone)
    let after = try Entry(kind: .nap, date: midnight, zone: zone)
    try check(before.day == "2025-12-31" && after.day == "2026-01-01")
    let updated = try Entry(kind: .meal, date: midnight, zone: .gmt, replacing: after)
    try check(updated.observedAt == after.observedAt)
    let corrected = try Entry(
      kind: .meal, date: midnight.addingTimeInterval(300), zone: .gmt, replacing: after)
    try check(corrected.observedAt == "2026-01-01T00:05:00+01:00")
    let earlier = try Entry(kind: .nap, date: now, zone: TimeZone(secondsFromGMT: 7200)!)
    let later = try Entry(kind: .meal, date: now.addingTimeInterval(1200), zone: zone)
    let tied = try Entry(kind: .hobby, date: now, zone: .gmt)
    var history = try Journal(pairing: pairing())
    for item in [earlier, later, tied] { try history.save(item) }
    try check(history.newestFirst.map(\.id) == [later.id] + [earlier.id, tied.id].sorted())
  }

  @MainActor
  static func lifecycle() async throws {
    let vault = temporaryVault()
    defer { try? FileManager.default.removeItem(at: vault.directory) }
    let keys = FakeKeys()
    let locked = Session(vault: vault, keychain: keys, authenticate: { _ in false })
    await locked.unlock()
    try check(locked.screen == .locked)
    try rejects(try locked.pair(pairing(), token: token))
    var sent: URLRequest?
    let session = Session(
      vault: vault, keychain: keys, authenticate: { _ in true },
      send: { request in
        sent = request
        return (200, receipt)
      })
    await session.unlock()
    try session.pair(pairing(), token: token)
    try rejects(try session.pair(pairing(2), token: token))
    let entry = try Entry(kind: .nap, date: now)
    try session.save(entry)
    session.resignActive()
    try check(session.journal == nil && session.screen == .locked && sent == nil)
    try rejects(try session.save(entry))
    await session.unlock()
    try check(session.screen == .locked)
    session.becomeActive()
    try check(session.screen == .locked)
    guard let credentials = keys.saved else { throw Failure(line: #line) }
    var pending = try vault.load(credentials)
    let original = try pending.prepare(now: now)
    let ahead = Date().addingTimeInterval(30 * 86400)
    try pending.receive(status: 500, body: Data(), now: ahead)
    try check(pending.retryDelay(now: ahead) == 2 && pending.retryDelay(now: Date()) == nil)
    try vault.persist(pending, using: credentials)
    await session.unlock()
    await session.upload?.value
    try check(sent?.httpBody == original && session.journal?.cursor == 1)
    session.lock()
    weak var prompting: Session?
    let resumed = Session(
      vault: vault, keychain: keys,
      authenticate: { _ in
        prompting?.resignActive()
        return true
      }, send: { _ in (403, Data()) })
    prompting = resumed
    await resumed.unlock()
    resumed.becomeActive()
    try check(resumed.screen == .journal && resumed.journal?.history[entry.id] == entry)
    resumed.lock()
    await session.unlock()
    session.erase()
    try check(!vault.exists && keys.saved == nil && session.journal == nil)
    await session.unlock()
    try session.pair(pairing(2), token: token)
    try check(session.journal?.history.isEmpty == true && session.journal?.cursor == 0)
    session.erase()
  }

  @MainActor
  static func lateReceipt() async throws {
    let vault = temporaryVault()
    defer { try? FileManager.default.removeItem(at: vault.directory) }
    let keys = FakeKeys()
    let (requests, sender) = AsyncStream<(URLRequest, CheckedContinuation<(Int, Data), Never>)>
      .makeStream()
    var uploads = requests.makeAsyncIterator()
    let session = Session(
      vault: vault, keychain: keys, authenticate: { _ in true },
      send: { request in
        await withCheckedContinuation { reply in
          sender.yield((request, reply))
        }
      })
    await session.unlock()
    try session.pair(pairing(), token: token)
    try session.save(Entry(kind: .nap, date: now))
    let original = session.upload
    guard let (request, reply) = await uploads.next(), let credentials = keys.saved else {
      throw Failure(line: #line)
    }
    let durable = try vault.load(credentials)
    try check(durable.inFlight != nil && durable.inFlight == request.httpBody)
    session.erase()
    await session.unlock()
    try session.pair(pairing(2), token: token)
    try session.save(Entry(kind: .caffeine, date: now))
    guard let (_, denied) = await uploads.next() else { throw Failure(line: #line) }
    reply.resume(returning: (200, receipt))
    await original?.value
    try check(session.journal?.cursor == 0 && session.journal?.pending.first?.kind == .caffeine)
    denied.resume(returning: (403, Data()))
    await session.upload?.value
    session.lock()
    await session.unlock()
    await session.upload?.value
    try check(session.journal?.denied == true && session.journal?.pending.count == 1)
    try rejects(try session.save(Entry(kind: .nap, date: now)))
    session.erase()
  }
}
