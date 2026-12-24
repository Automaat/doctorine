import Foundation
import LocalAuthentication

#if canImport(XCTest)
  import XCTest
  @testable import Doctorine

  final class QuickSessionTests: XCTestCase {
    @MainActor func testQuickInterruptedSave() async throws {
      try await QuickSessionScenarios().interruptedSave()
    }

    @MainActor func testQuickRequiresActiveAuthentication() async throws {
      try await QuickSessionScenarios().authentication()
    }

    @MainActor func testQuickDeniedUpload() async throws {
      try await QuickSessionScenarios().denial()
    }

    @MainActor func testQuickPairingChange() async throws {
      try await QuickSessionScenarios().pairingChange()
    }

    @MainActor func testQuickOptOutAndRefusal() async throws {
      try await QuickSessionScenarios().optOut()
    }
  }
#endif

private func requireValue<T>(_ value: T?, line: UInt = #line) throws -> T {
  guard let value else { throw QuickFailure(line: line) }
  return value
}

private final class QuickTestKeys: CredentialStore {
  var saved: Credentials?

  func read(using context: LAContext) throws -> Credentials? { saved }
  func insert(_ credentials: Credentials) throws { saved = credentials }
  func erase() throws { saved = nil }
}

@MainActor
private final class QuickSessionFixture {
  let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
  let keys = QuickTestKeys()
  let access = QuickAccess(quietStart: 22, quietEnd: 7)
  let noon = Date(timeIntervalSince1970: 1_767_268_800)
  var vault: Vault { Vault(directory: root.appendingPathComponent("journal")) }
  var inbox: QuickInbox { QuickInbox(directory: root.appendingPathComponent("quick")) }

  func session(
    authenticate: @escaping (LAContext) async throws -> Bool = { _ in true },
    send: @escaping (URLRequest) async -> (Int, Data) = { _ in (409, Data()) }
  ) -> Session {
    Session(
      vault: vault, keychain: keys, authenticate: authenticate, send: send,
      quickInbox: inbox)
  }

  func pair(_ session: Session, account: Int32 = 1) async throws {
    await session.unlock()
    let pairing = try Pairing(
      origin: "https://journal.invalid", account: account, client: 2, journalRevision: 3)
    try session.pair(pairing, token: "dsync_" + String(repeating: "a", count: 43))
  }

  func select(_ metric: QuickMetric, score: Int, token: UUID? = nil) throws {
    try inbox.select(
      token: token ?? inbox.widgetToken(), issued: noon, metric: metric, score: score,
      now: noon, zone: .gmt)
  }

  func persisted() throws -> Journal {
    try vault.load(requireValue(keys.saved))
  }

  func assertDrained(_ access: QuickAccess) throws {
    try inbox.drain(
      access: access,
      alreadySaved: { _ in false },
      save: { _ in throw QuickFailure(line: #line) })
  }
}

@MainActor
struct QuickSessionScenarios {
  private enum Interruption: Error { case afterSave }

  func interruptedSave() async throws {
    try await interruptedDrain(uploaded: false)
    try await interruptedDrain(uploaded: true)
  }

  private func interruptedDrain(uploaded: Bool) async throws {
    let fixture = QuickSessionFixture()
    defer { try? FileManager.default.removeItem(at: fixture.root) }
    let first = fixture.session(send: { _ in (200, Data(#"{"cursor":1}"#.utf8)) })
    try await fixture.pair(first)
    try first.configureQuick(fixture.access)
    try fixture.select(.energy, score: 4)
    try fixture.select(.sleepiness, score: 2)

    // Exit the drain after vault persistence, before it removes the first item.
    var savedID: String?
    do {
      try fixture.inbox.drain(
        access: fixture.access, alreadySaved: { _ in false },
        save: { rating in
          savedID = rating.id.uuidString.lowercased()
          try first.save(Entry(quick: rating))
          throw Interruption.afterSave
        })
      throw QuickFailure(line: #line)
    } catch Interruption.afterSave {}
    // An uploaded entry remains in history after leaving the pending queue.
    if uploaded { await first.upload?.value }
    first.lock()
    let id = try requireValue(savedID)
    let before = try fixture.persisted()
    try expect(before.pending.map(\.id) == (uploaded ? [] : [id]))
    let original = try requireValue(before.history[id])
    try expect(original.scores == ["energy": 4] && original.revision == 1)

    // The later item is still cancellable, the already saved one is not.
    let inbox = fixture.inbox
    try inbox.undo(token: inbox.widgetToken(), issued: fixture.noon, now: fixture.noon)
    try reject(inbox.undo(token: inbox.widgetToken(), issued: fixture.noon, now: fixture.noon))
    try fixture.select(.sleepiness, score: 2)

    let restarted = fixture.session()
    await restarted.unlock()
    await restarted.upload?.value
    let after = try fixture.persisted()
    try expect(after.history.count == 2 && after.history[id] == original)
    let second = try requireValue(after.pending.last)
    try expect(second.id != id && second.revision == 1)
    try expect(after.pending == (uploaded ? [second] : [original, second]))
    try expect(second.scores == ["sleepiness": 2] && second.instant == fixture.noon)
    try expect(after.history[second.id] == second)
    try fixture.assertDrained(fixture.access)
    restarted.lock()
  }

  func authentication() async throws {
    let fixture = QuickSessionFixture()
    defer { try? FileManager.default.removeItem(at: fixture.root) }
    let first = fixture.session()
    try await fixture.pair(first)
    try first.configureQuick(fixture.access)
    first.resignActive()
    try fixture.select(.energy, score: 3)
    let token = try fixture.inbox.widgetToken()
    let refused = fixture.session(authenticate: { _ in false })
    await refused.unlock()
    refused.becomeActive()
    try expect(refused.screen == .locked)
    try expect(try fixture.persisted().history.isEmpty)
    try expect(try fixture.inbox.widgetToken() == token)

    weak var authenticating: Session?
    let resumed = fixture.session(authenticate: { _ in
      authenticating?.resignActive()
      return true
    })
    authenticating = resumed
    await resumed.unlock()
    resumed.resumeBackgroundHealth()
    try expect(try fixture.persisted().history.isEmpty)
    try expect(try fixture.inbox.widgetToken() == token)
    resumed.becomeActive()
    await resumed.upload?.value
    let active = try fixture.persisted()
    try expect(active.pending.count == 1 && active.pending.first?.scores == ["energy": 3])
    try fixture.assertDrained(fixture.access)
    resumed.lock()
  }

  func denial() async throws {
    let fixture = QuickSessionFixture()
    defer { try? FileManager.default.removeItem(at: fixture.root) }
    let session = fixture.session(send: { _ in (403, Data()) })
    try await fixture.pair(session)
    try session.configureQuick(fixture.access)
    let existing = try Entry(kind: .nap, date: fixture.noon)
    try session.save(existing)
    try fixture.select(.sleepiness, score: 1)
    let token = try fixture.inbox.widgetToken()
    await session.upload?.value
    try expect(try fixture.persisted().denied)
    try reject(fixture.inbox.access())
    try reject(fixture.select(.energy, score: 1, token: token))
    session.lock()
    let restarted = fixture.session()
    await restarted.unlock()
    try reject(restarted.configureQuick(fixture.access))
    try expect(try fixture.persisted().history == [existing.id: existing])
    try expect(try fixture.persisted().pending == [existing])
    restarted.lock()
  }

  func optOut() async throws {
    let fixture = QuickSessionFixture()
    defer { try? FileManager.default.removeItem(at: fixture.root) }
    let session = fixture.session()
    try await fixture.pair(session)
    try reject(fixture.inbox.access())
    let date = Date().addingTimeInterval(600)
    let hour = Calendar.current.component(.hour, from: date)
    let access = QuickAccess(quietStart: (hour + 4) % 24, quietEnd: (hour + 5) % 24)
    try session.configureQuick(access)
    do {
      try await QuickReminders.shared.schedule(
        inbox: fixture.inbox, access: access, metric: .energy, date: date,
        authorize: { false }, stillEnabled: { true })
      throw QuickFailure(line: #line)
    } catch QuickError.unavailable {}
    try expect(try fixture.inbox.reminder() == nil)
    let prompt = try fixture.inbox.schedule(
      access: access, metric: .energy, date: date, now: Date(), zone: .current)
    try fixture.inbox.select(
      token: fixture.inbox.widgetToken(), issued: date, metric: .energy, score: 2,
      now: date, zone: .current)
    session.resumeBackgroundHealth()
    try expect(try fixture.persisted().history.isEmpty)
    try session.configureQuick(nil)
    try expect(try fixture.persisted().quickAccess == nil)
    try reject(
      fixture.inbox.respond(
        id: prompt.id, score: 1, authorized: true, now: date, zone: .current))
    session.lock()
    try reject(session.configureQuick(access))
    await session.unlock()
    try expect(try fixture.persisted().history.isEmpty)
    session.lock()
  }

  func pairingChange() async throws {
    for account: Int32 in [1, 2] {
      let fixture = QuickSessionFixture()
      defer { try? FileManager.default.removeItem(at: fixture.root) }
      let session = fixture.session()
      try await fixture.pair(session)
      try session.configureQuick(fixture.access)
      try fixture.select(.energy, score: 5)
      let oldToken = try fixture.inbox.widgetToken()
      session.erase()
      try expect(!fixture.vault.exists && fixture.keys.saved == nil)
      try reject(fixture.inbox.access())
      try await fixture.pair(session, account: account)
      try reject(fixture.inbox.access())
      let fresh = QuickAccess(quietStart: 22, quietEnd: 7)
      try session.configureQuick(fresh)
      try expect(try fixture.inbox.access().generation != fixture.access.generation)
      try reject(fixture.select(.energy, score: 5, token: oldToken))
      session.lock()

      // Simulate a stale inbox restored after re-pairing, even for the same account.
      try fixture.inbox.enable(fixture.access)
      try fixture.select(.energy, score: 5)
      let restarted = fixture.session()
      await restarted.unlock()
      try expect(restarted.screen == .journal)
      try expect(try fixture.persisted().history.isEmpty)
      try expect(try fixture.persisted().pending.isEmpty)
      try reject(fixture.inbox.access())
      restarted.lock()
    }
  }
}
