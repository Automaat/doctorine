import Foundation
import HealthKit
import LocalAuthentication

#if canImport(XCTest)
  import XCTest
  @testable import Doctorine

  final class HealthKitTests: XCTestCase {
    @MainActor func testHealthKitLifecycle() async throws { try await HealthScenarios.lifecycle() }
    @MainActor func testHealthKitReceiptConflict() async throws {
      try await HealthScenarios.receiptConflict()
    }
    @MainActor func testHealthKitMapping() async throws { try HealthScenarios.mapping() }
    @MainActor func testHealthKitOverlap() async throws { try HealthScenarios.overlap() }
    @MainActor func testHealthKitRestart() async throws { try await HealthScenarios.restart() }
    @MainActor func testHealthKitCorrections() async throws {
      try await HealthScenarios.corrections()
    }
    @MainActor func testHealthKitStop() async throws { try await HealthScenarios.stop() }
    @MainActor func testHealthKitBackground() async throws {
      try await HealthScenarios.background()
    }
    @MainActor func testHealthKitWakeSession() async throws { try HealthScenarios.wakeSession() }
    @MainActor func testHealthKitRejectedWrite() async throws {
      try await HealthScenarios.rejectedWrite()
    }
    @MainActor func testHealthKitRegistration() async throws {
      try await HealthScenarios.registration()
    }
  }
#else
  @main
  private struct LocalHealthTests {
    static func main() async throws {
      try HealthScenarios.wakeSession()
      try await HealthScenarios.rejectedWrite()
      try await HealthScenarios.registration()
      if CommandLine.arguments.contains("--corrections-only") {
        print("HealthKit wake session, rejected write and registration scenarios passed")
        return
      }
      try await HealthScenarios.lifecycle()
      try await HealthScenarios.receiptConflict()
      if CommandLine.arguments.contains("--wiring") {
        print("HealthKit lifecycle and receipt conflict scenarios passed")
        return
      }
      try HealthScenarios.mapping()
      try HealthScenarios.overlap()
      try await HealthScenarios.restart()
      try await HealthScenarios.corrections()
      try await HealthScenarios.stop()
      try await HealthScenarios.background()
      print("Eleven synthetic HealthKit scenarios passed")
    }
  }
#endif

private struct HealthFailure: Error { let line: UInt }

private func verify(_ condition: @autoclosure () throws -> Bool, line: UInt = #line) throws {
  if try !condition() { throw HealthFailure(line: line) }
}

@MainActor
private final class FakeReader: HealthReading {
  var authorized: [HealthMetric] = []
  var anchors: [Data?] = []
  var delta = HealthDelta(anchor: Data([1]), readable: false)
  var observer: (@MainActor (Bool) async -> Void)?
  var cancelAuthorization = false
  var failQuery = false

  func authorize(_ metric: HealthMetric) async throws {
    if cancelAuthorization { throw CancellationError() }
    authorized.append(metric)
  }

  func changes(for stream: HealthStream) async throws -> HealthDelta {
    anchors.append(stream.anchor)
    if failQuery { throw JournalError.unavailable }
    return delta
  }

  func observe(_ metric: HealthMetric, update: @escaping @MainActor (Bool) async -> Void)
    async throws
  {
    observer = update
  }

  func stop(_ metric: HealthMetric) { observer = nil }

  func notify(_ success: Bool = true) async throws {
    guard let observer else { throw HealthFailure(line: #line) }
    var completions = 0
    await AppleHealthReader.deliver(success, update: observer) { completions += 1 }
    try verify(completions == 1)
  }
}

private final class FakeHealthKeys: HealthCredentialStore {
  var saved: HealthCredentials?
  func insert(_ credentials: HealthCredentials) throws {
    guard saved == nil else { throw JournalError.invalidPairing }
    saved = credentials
  }
  func read() throws -> HealthCredentials? { saved }
  func erase() throws { saved = nil }
}

private final class JournalKeys: CredentialStore {
  var saved: Credentials?
  func insert(_ credentials: Credentials) throws { saved = credentials }
  func read(using context: LAContext) throws -> Credentials? { saved }
  func erase() throws { saved = nil }
}

@MainActor
private final class HealthFixture {
  let reader = FakeReader()
  let vault: HealthVault
  let credentials: HealthCredentials
  let keys = FakeHealthKeys()
  var available = true
  var uploads: [Data] = []
  var receipt = HealthReceipt(cursor: 0, batchID: nil)
  var failure: Int?
  var rejectWrite = false
  var loseReceipt = false
  var offline = false
  var onSend: (() -> Void)?
  var requests = 0

  init() throws {
    #if canImport(XCTest)
      let root = FileManager.default.temporaryDirectory
    #else
      let root = URL(fileURLWithPath: CommandLine.arguments[0]).deletingLastPathComponent()
    #endif
    vault = HealthVault(directory: root.appendingPathComponent(UUID().uuidString))
    let pairing = try Pairing(
      origin: "https://health.invalid", account: 1, client: 1, journalRevision: 7)
    credentials = try HealthCredentials(
      journal: pairing, client: 2, token: "dsync_" + String(repeating: "a", count: 43))
    try keys.insert(credentials)
  }

  func open() throws -> HealthSync {
    let sync = HealthSync(
      reader: reader, vault: vault, keys: keys, unlocked: { self.available }, send: respond)
    sync.resume(journal: credentials.pairing.journal)
    try verify(sync.pairing == credentials.pairing)
    return sync
  }

  func respond(_ request: URLRequest) async -> (Int, Data) {
    requests += 1
    guard request.url?.absoluteString == "https://health.invalid/api/sync/healthkit/v1",
      request.httpMethod == "POST", !request.httpShouldHandleCookies,
      request.value(forHTTPHeaderField: "Authorization") == "Bearer " + credentials.token,
      let data = request.httpBody,
      let object = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
      object["account_id"] as? Int == 1, object["client_id"] as? Int == 2,
      object["consent_revision"] as? Int == 3
    else { return (400, Data()) }
    if let failure { return (failure, Data()) }
    if let batch = object["batch_id"] as? String {
      uploads.append(data)
      onSend?()
      if rejectWrite { return (400, Data()) }
      if offline { return (0, Data()) }
      receipt = HealthReceipt(cursor: receipt.cursor + 1, batchID: batch)
      if loseReceipt { return (0, Data()) }
    }
    return (200, (try? JSONEncoder().encode(receipt)) ?? Data())
  }
}

@MainActor
private enum HealthScenarios {
  static let now = Date(timeIntervalSince1970: 1_767_225_600)
  static let point = HealthPoint(id: String(repeating: "a", count: 64), at: now, value: 73)
  static let added = HealthDelta(anchor: Data([1]), added: [point])

  static func lifecycle() async throws {
    let f = try HealthFixture()
    try f.keys.erase()
    let local = Vault(directory: f.vault.directory.appendingPathExtension("journal"))
    defer {
      try? f.vault.erase()
      try? FileManager.default.removeItem(at: local.directory)
    }
    let keys = JournalKeys()
    let sync = HealthSync(
      reader: f.reader, vault: f.vault, keys: f.keys,
      unlocked: { f.available }, send: f.respond)
    let session = Session(
      vault: local, keychain: keys, health: sync, authenticate: { _ in true },
      send: { _ in (0, Data()) })
    await session.unlock()
    let journal = f.credentials.pairing.journal
    let token = "dsync_" + String(repeating: "b", count: 43)
    try session.pair(journal, token: token)
    try verify(f.requests == 0 && sync.pairing == nil && f.reader.authorized.isEmpty)
    for (client, key) in [(journal.client, f.credentials.token), (2, token)] {
      do {
        try session.pairHealth(client: client, token: key)
        throw HealthFailure(line: #line)
      } catch JournalError.invalidPairing {}
    }
    try session.pairHealth(client: 2, token: f.credentials.token)
    try verify(keys.saved?.token == token && f.keys.saved?.token == f.credentials.token)
    try verify(f.requests == 0 && f.reader.authorized.isEmpty)
    f.reader.delta = added
    try await sync.enable(.weight, revision: 3, now: now)
    await sync.jobs[.weight]?.value
    try verify(f.reader.authorized == [.weight] && sync.streams.count == 1)
    try verify(sync.streams[.weight]?.cursor == 1 && session.journal?.cursor == 0)
    try verify(session.journal?.pairing == journal && session.journal?.history.isEmpty == true)
    session.resignActive()
    try verify(session.screen == .locked && session.journal == nil && sync.pairing != nil)
    f.available = false
    session.lock()
    session.resumeBackgroundHealth()
    try verify(sync.streams.isEmpty && sync.pairing == nil)
    f.available = true
    session.resumeBackgroundHealth()
    await sync.jobs[.weight]?.value
    try verify(session.journal == nil && sync.streams[.weight]?.cursor == 1)
    session.becomeActive()
    await session.unlock()
    try verify(
      session.journal?.pairing.journalRevision == 7 && sync.streams[.weight]?.revision == 3)
    session.erase()
    try verify(keys.saved == nil && f.keys.saved == nil && !local.exists && sync.pairing == nil)
    try verify(!FileManager.default.fileExists(atPath: f.vault.directory.path))
  }

  static func receiptConflict() async throws {
    let f = try HealthFixture()
    defer { try? f.vault.erase() }
    let sync = try f.open()
    f.reader.delta = added
    f.offline = true
    try await sync.enable(.weight, revision: 3, now: now)
    await sync.jobs[.weight]?.value
    let pending = try sync.streams[.weight]?.pending?.encoded()
    try verify(pending != nil && pending == f.uploads.first)
    f.reader.delta = HealthDelta(
      anchor: Data([2]),
      added: [
        HealthPoint(id: point.id, at: now, value: 71)
      ])
    try await f.reader.notify()
    try verify(f.uploads.count == 2 && f.uploads[1] == pending)
    f.receipt = HealthReceipt(cursor: 1, batchID: UUID().uuidString.lowercased())
    try await f.reader.notify()
    try verify(sync.streams[.weight]?.status == .conflict && sync.refresh(.weight) == nil)
    let count = f.requests
    sync.lock()
    let restored = try f.open()
    let held = restored.streams[.weight]
    try verify(held?.status == .conflict && held?.cursor == 0 && held?.anchor == nil)
    try verify(try held?.pending?.encoded() == pending && held?.acknowledged.isEmpty == true)
    try verify(restored.refresh(.weight) == nil && f.requests == count)
    try restored.erase()

    let conflict = try HealthFixture()
    defer { try? conflict.vault.erase() }
    conflict.reader.delta = added
    conflict.failure = 409
    let blocked = try conflict.open()
    try await blocked.enable(.weight, revision: 3, now: now)
    await blocked.jobs[.weight]?.value
    try verify(blocked.streams[.weight]?.status == .conflict && conflict.uploads.isEmpty)
    try verify(blocked.streams[.weight]?.pending != nil && blocked.streams[.weight]?.anchor == nil)
    try verify(blocked.refresh(.weight) == nil && conflict.requests == 1)
    try blocked.erase()
  }

  static func mapping() throws {
    func quantity(_ type: HKQuantityTypeIdentifier, _ value: Double, _ unit: HKUnit)
      -> HKQuantitySample
    {
      HKQuantitySample(
        type: HKQuantityType(type), quantity: HKQuantity(unit: unit, doubleValue: value),
        start: now, end: now)
    }
    let mass = quantity(.bodyMass, 72000, .gram())
    let reading = try AppleHealthReader.convert(mass, metric: .weight)
    try verify(reading?.value == 72 && reading?.id.count == 64)
    let heart = quantity(.restingHeartRate, 1, .count().unitDivided(by: .second()))
    try verify(try AppleHealthReader.convert(heart, metric: .restingHeart)?.value == 60)
    let pair = HKCorrelation(
      type: HKCorrelationType(.bloodPressure), start: now, end: now,
      objects: [
        quantity(.bloodPressureSystolic, 110, .millimeterOfMercury()),
        quantity(.bloodPressureDiastolic, 68, .millimeterOfMercury()),
      ])
    let pressure = try AppleHealthReader.convert(pair, metric: .pressure)
    try verify(pressure?.value == 110 && pressure?.diastolic == 68)
    let awake = HKCategorySample(
      type: HKCategoryType(.sleepAnalysis),
      value: HKCategoryValueSleepAnalysis.awake.rawValue, start: now,
      end: now.addingTimeInterval(30))
    try verify(try AppleHealthReader.convert(awake, metric: .sleep) == nil)
  }

  static func overlap() throws {
    var stream = HealthStream(metric: .sleep, revision: 3, since: now)
    let a = HealthPoint(id: "a", at: now, value: 60, end: now.addingTimeInterval(3600))
    let b = HealthPoint(
      id: "b", at: now.addingTimeInterval(1200), value: 60,
      end: now.addingTimeInterval(4800))
    stream.ingest(HealthDelta(anchor: Data([1]), added: [a, b, a]))
    let merged = HealthProjection.readings(.sleep, stream.points)
    try verify(merged.count == 1 && merged.values.first?.value == 80)
    stream.ingest(HealthDelta(anchor: Data([2]), removed: ["a"]))
    try verify(HealthProjection.readings(.sleep, stream.points).values.first?.value == 60)
    let zero = HealthPoint(id: "day", at: now, value: 0)
    try verify(HealthProjection.readings(.steps, ["day": zero]).values.first?.value == 0)
    try verify(HealthProjection.readings(.steps, [:]).isEmpty)
  }

  static func wakeSession() throws {
    func fragment(_ id: String, _ start: Int, _ end: Int) -> HealthPoint {
      HealthPoint(
        id: id, at: now.addingTimeInterval(Double(start * 60)), value: Double(end - start),
        end: now.addingTimeInterval(Double(end * 60)))
    }
    let first = fragment("first", -90, -20)
    let second = fragment("second", -10, 390)
    let nap = fragment("nap", 840, 900)
    let readings = HealthProjection.readings(
      .sleep, ["nap": nap, "second": second, "first": first])
    let night = readings["2026-01-01"]
    try verify(readings.count == 1 && night?.value == 470)
    try verify(night?.at == first.at && night?.end == second.end)
    let earlier = fragment("earlier", -70, 390)
    let separate = HealthProjection.readings(.sleep, ["night": earlier, "nap": nap])
    try verify(separate["2026-01-01"]?.value == 460 && separate["2026-01-01"]?.end == earlier.end)
  }

  static func rejectedWrite() async throws {
    let f = try HealthFixture()
    defer { try? f.vault.erase() }
    var pressure = HealthStream(metric: .pressure, revision: 3, since: now)
    let invalid = HealthPoint(id: "bad", at: now, value: 80, diastolic: 120)
    let valid = HealthPoint(id: "good", at: now, value: 120, diastolic: 80)
    let future = HealthPoint(id: "later", at: now.addingTimeInterval(60), value: 117, diastolic: 73)
    let delta = HealthDelta(anchor: Data([3]), added: [invalid, future, valid])
    try verify(pressure.ingest(delta, readAt: now))
    pressure.prepare(f.credentials.pairing)
    try verify(pressure.pending?.changes?.map(\.id) == ["good"] && pressure.anchor == nil)
    try verify(!pressure.ingest(delta, readAt: future.at))
    try verify(pressure.points["later"] == future && pressure.points["bad"] == nil)

    f.reader.delta = added
    f.rejectWrite = true
    let sync = try f.open()
    try await sync.enable(.weight, revision: 3, now: now)
    await sync.jobs[.weight]?.value
    let held = sync.streams[.weight]
    try verify(held?.status == .rejected && held?.cursor == 0 && held?.anchor == nil)
    try verify(held?.pending == nil && f.uploads.count == 1)
    f.rejectWrite = false
    let corrected = HealthPoint(id: point.id, at: now, value: 72)
    f.reader.delta = HealthDelta(anchor: Data([2]), added: [corrected])
    try await f.reader.notify()
    try verify(f.uploads.count == 2 && f.reader.anchors == [nil, nil])
    try verify(sync.streams[.weight]?.acknowledged[point.id]?.value == 72)
    try verify(sync.streams[.weight]?.cursor == 1 && sync.streams[.weight]?.anchor == Data([2]))
    try sync.erase()
  }

  static func registration() async throws {
    let registrations = HealthRegistrations()
    let first = registrations.start(.steps) { throw JournalError.unavailable }
    let second = registrations.start(.steps) { throw HealthFailure(line: #line) }
    for waiter in [first, second] {
      do {
        try await waiter.value
        throw HealthFailure(line: #line)
      } catch JournalError.unavailable {}
    }
    try await registrations.start(.steps) {}.value
  }

  static func restart() async throws {
    let f = try HealthFixture()
    defer { try? f.vault.erase() }
    let first = try f.open()
    try verify(f.reader.authorized.isEmpty && f.requests == 0)
    f.reader.delta = added
    f.offline = true
    try await first.enable(.weight, revision: 3, now: now)
    await first.jobs[.weight]?.value
    try verify(f.uploads.count == 1 && first.streams[.weight]?.status == .queued)
    first.lock()
    let other = try HealthCredentials(
      journal: f.credentials.pairing.journal, client: 2, token: f.credentials.token)
    do {
      _ = try f.vault.load(.weight, using: other)
      throw HealthFailure(line: #line)
    } catch is HealthFailure { throw HealthFailure(line: #line) } catch {}
    f.reader.delta = HealthDelta(anchor: Data([2]), readable: false)
    let unreadable = try f.open()
    await unreadable.jobs[.weight]?.value
    try verify(f.uploads.count == 1 && unreadable.streams[.weight]?.status == .noReadableData)
    unreadable.lock()
    f.reader.delta = added
    f.offline = false
    f.loseReceipt = true
    let second = try f.open()
    await second.jobs[.weight]?.value
    try verify(f.uploads.count == 2 && f.uploads[0] == f.uploads[1])
    try verify(f.reader.anchors == [nil, nil, nil])
    second.lock()
    f.loseReceipt = false
    let third = try f.open()
    await third.jobs[.weight]?.value
    try verify(f.uploads.count == 2 && third.streams[.weight]?.cursor == 1)
    try verify(third.streams[.weight]?.anchor == Data([1]))
    try verify(third.streams[.weight]?.lastSync != nil && third.streams[.weight]?.pending == nil)
    try third.erase()
    try verify(try f.vault.load(.weight, using: f.credentials) == nil)
  }

  static func corrections() async throws {
    try await partialOptInDay()
    let f = try HealthFixture()
    defer { try? f.vault.erase() }
    let sync = try f.open()
    f.reader.delta = added
    try await sync.enable(.weight, revision: 3, now: now)
    await sync.jobs[.weight]?.value
    try await f.reader.notify()
    try verify(f.uploads.count == 1)
    let corrected = HealthPoint(id: point.id, at: now, value: 71)
    f.reader.delta = HealthDelta(anchor: Data([2]), added: [corrected])
    try await f.reader.notify()
    try verify(sync.streams[.weight]?.acknowledged[point.id]?.value == 71)
    f.reader.delta = HealthDelta(anchor: Data([3]), removed: [point.id])
    try await f.reader.notify()
    try verify(f.uploads.count == 3 && sync.streams[.weight]?.acknowledged.isEmpty == true)
    try verify(String(decoding: f.uploads[2], as: UTF8.self).contains(#""deleted":true"#))
    sync.lock()
  }

  private static func partialOptInDay() async throws {
    let f = try HealthFixture()
    defer { try? f.vault.erase() }
    let sync = try f.open()
    defer { sync.lock() }
    let day = "2026-01-01"
    let afternoon = now.addingTimeInterval(15 * 3600)
    try await sync.enable(.steps, revision: 3, now: afternoon)
    await sync.jobs[.steps]?.value
    try verify(sync.streams[.steps]?.since == now && f.requests == 0)
    try verify(sync.streams[.steps]?.status == .noReadableData)

    // The first UTC bucket is still open. Each statistics refresh replaces its total.
    let first = HealthPoint(id: day, at: now, value: 320)
    f.reader.delta = HealthDelta(anchor: Data([2]), added: [first], replaceSteps: true)
    try await f.reader.notify()
    try verify(sync.streams[.steps]?.acknowledged[day]?.value == 320)
    try verify(sync.streams[.steps]?.acknowledged[day]?.coverage == .partial)
    try verify(String(decoding: f.uploads[0], as: UTF8.self).contains(#""coverage":"partial""#))
    f.reader.delta = HealthDelta(anchor: Data([3]), readable: false)
    try await f.reader.notify()
    try verify(f.uploads.count == 1 && sync.streams[.steps]?.anchor == Data([2]))
    try verify(sync.streams[.steps]?.acknowledged[day]?.value == 320)
    let revised = HealthPoint(id: day, at: now, value: 280)
    f.reader.delta = HealthDelta(anchor: Data([4]), added: [revised], replaceSteps: true)
    try await f.reader.notify()
    try verify(sync.streams[.steps]?.acknowledged[day]?.value == 280)
    try verify(sync.streams[.steps]?.acknowledged[day]?.coverage == .partial)
    f.reader.delta = HealthDelta(anchor: Data([5]), replaceSteps: true)
    try await f.reader.notify()
    try verify(f.uploads.count == 3 && sync.streams[.steps]?.acknowledged.isEmpty == true)
    try verify(String(decoding: f.uploads[2], as: UTF8.self).contains(#""deleted":true"#))
    try verify(!String(decoding: f.uploads[2], as: UTF8.self).contains("coverage"))

    let tomorrow = now.addingTimeInterval(86400)
    let next = "2026-01-02"
    let zero = HealthPoint(id: next, at: tomorrow, value: 0)
    let pairing = f.credentials.pairing
    var stream = HealthStream(metric: .steps, revision: 3, since: now)
    let observed = HealthDelta(
      anchor: Data([6]), added: [first, zero], replaceSteps: true,
      coverage: [day: .complete, next: .complete])
    stream.ingest(observed, readAt: tomorrow.addingTimeInterval(3600))
    stream.prepare(pairing)
    guard let pending = stream.pending else { throw HealthFailure(line: #line) }
    try verify(pending.changes?.map(\.coverage) == [.partial, .partial])
    let original = try pending.encoded()
    let later = tomorrow.addingTimeInterval(86400)
    stream.ingest(HealthDelta(anchor: Data([7])), readAt: later)
    stream.prepare(pairing)
    try verify(try stream.pending?.encoded() == original)
    try stream.acknowledge(HealthReceipt(cursor: 1, batchID: pending.batchID))
    stream.prepare(pairing)
    try verify(stream.pending == nil && stream.acknowledged[next]?.coverage == .partial)
    stream.ingest(observed, readAt: later)
    stream.prepare(pairing)
    guard let changes = stream.pending?.changes, changes.count == 1 else {
      throw HealthFailure(line: #line)
    }
    try verify(changes[0].id == next && changes[0].coverage == .complete)
    try verify(changes[0].firstDay == day && changes[0].value == 0)
    var unknown = HealthStream(metric: .steps, revision: 3, since: now)
    unknown.ingest(HealthDelta(anchor: Data([8]), added: [zero]), readAt: later)
    unknown.prepare(pairing)
    try verify(unknown.pending?.changes?.first?.coverage == .unknown)
  }

  static func stop() async throws {
    let f = try HealthFixture()
    defer { try? f.vault.erase() }
    let sync = try f.open()
    f.reader.cancelAuthorization = true
    do {
      try await sync.enable(.weight, revision: 3)
      throw HealthFailure(line: #line)
    } catch is CancellationError {}
    try verify(sync.streams.isEmpty)
    f.reader.cancelAuthorization = false
    f.reader.delta = added
    f.failure = 403
    try await sync.enable(.weight, revision: 3, now: now)
    await sync.jobs[.weight]?.value
    try verify(sync.streams[.weight]?.status == .denied && f.uploads.isEmpty)
    sync.lock()
    let restarted = try f.open()
    try verify(restarted.refresh(.weight) == nil && f.requests == 1)
    try restarted.disable(.weight)
    try verify(try f.vault.load(.weight, using: f.credentials)?.status == .denied)
    try restarted.erase()
  }

  static func background() async throws {
    let f = try HealthFixture()
    defer { try? f.vault.erase() }
    let sync = try f.open()
    try await sync.enable(.weight, revision: 3, now: now)
    await sync.jobs[.weight]?.value
    try verify(sync.streams[.weight]?.status == .noReadableData && f.requests == 0)
    try await f.reader.notify(false)
    try verify(sync.observerErrors.contains(.weight))
    f.reader.failQuery = true
    try await f.reader.notify()
    try verify(sync.streams[.weight]?.status == .unavailable)
    f.reader.failQuery = false
    f.available = false
    f.reader.delta = added
    try await f.reader.notify()
    try verify(f.requests == 0)
    f.available = true
    f.onSend = { [weak sync] in sync?.lock() }
    try await f.reader.notify()
    try verify(sync.streams.isEmpty && f.uploads.count == 1)
    try verify(try f.vault.load(.weight, using: f.credentials)?.cursor == 0)
    try await f.reader.notify()
    try verify(f.uploads.count == 1)
    try sync.erase()
  }
}
