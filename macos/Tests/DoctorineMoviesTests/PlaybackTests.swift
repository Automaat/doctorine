import DoctorineSync
import Foundation
import Testing

@testable import DoctorineMovies

let owner = String(repeating: "a", count: 32)
private let movie = String(repeating: "b", count: 32)
let start = Date(timeIntervalSince1970: 0)

func fixture(account: Int = 1, consent: Int = 2) throws -> Pairing {
  let config = try Configuration(
    doctorine: "https://app.invalid", key: "dsync_" + String(repeating: "k", count: 43),
    account: account, client: 3, consent: consent, jellyfin: "https://movies.invalid",
    token: String(repeating: "t", count: 32))
  return Pairing(id: UUID(), config: config, owner: owner)
}

private let identity = """
  {"Id":"\(owner)","Name":"omit","Policy":{"IsAdministrator":false,"EnableRemoteControlOfOtherUsers":false}}
  """

private func payload(_ user: String, type: String = "Movie", second: Int) -> String {
  """
  {"Id":"stream","UserId":"\(user)","UserName":"omit","LastPlaybackCheckIn":"1970-01-01T00:00:\(String(format: "%02d", second)).1234567Z",
   "NowPlayingItem":{"Type":"\(type)","Name":"omit","Id":"\(movie)","RunTimeTicks":99999999999,"Path":"omit"},
   "PlayState":{"IsPaused":false,"PositionTicks":\(second * 10_000_000)}}
  """
}

@Test func onlyOwnMovieProgressSurvives() async throws {
  let pairing = try fixture()
  var observation = Observation(zone: .gmt)
  var queue = Queue(pairing)
  for second in [0, 10] {
    let own = payload(owner, second: second)
    let other = payload(movie, second: second)
    let episode = payload(owner, type: "Episode", second: second)
    let provider = Jellyfin(config: pairing.config) { request in
      #expect(request.httpMethod == "GET")
      #expect(request.url?.host == "movies.invalid")
      #expect(request.url?.query == nil)
      #expect(
        request.value(forHTTPHeaderField: "Authorization")
          == "MediaBrowser Token=\"\(pairing.config.token)\"")
      if request.url?.path == "/Users/Me" { return (200, Data(identity.utf8)) }
      #expect(request.url?.path == "/Sessions")
      return (200, Data("[\(own),\(own),\(other),\(episode),{}]".utf8))
    }
    let rows = try await provider.snapshot(owner: owner)
    #expect(rows.count == 2)
    try observation.record(
      rows, at: start.addingTimeInterval(Double(second) + 1), into: &queue.days)
  }
  let preview = try queue.preview()
  #expect(preview.contains("1 observed playback · 10 s · partial"))
  let saved = String(decoding: try JSONEncoder().encode(queue), as: UTF8.self)
  for value in [
    "omit", "stream", movie, owner, ".invalid", pairing.config.token, pairing.config.key,
  ] {
    #expect(!preview.contains(value))
    #expect(!saved.contains(value))
  }
}

@Test func rejectsElevatedChangedAndUnavailableUsers() async throws {
  let pairing = try fixture()
  for user in [
    identity.replacingOccurrences(of: owner, with: movie),
    identity.replacingOccurrences(of: "false", with: "true"),
  ] {
    let provider = Jellyfin(config: pairing.config) { request in
      #expect(request.url?.path == "/Users/Me")
      return (200, Data(user.utf8))
    }
    await #expect(throws: MovieError.access) { try await provider.snapshot(owner: owner) }
  }
  let missing = Jellyfin(config: pairing.config) { _ in (200, Data("{}".utf8)) }
  await #expect(throws: MovieError.unavailable) { try await missing.snapshot(owner: owner) }
}

@Test func accessLossStopsObservationAndFreezesQueue() async throws {
  let pairing = try fixture()
  var queue = Queue(pairing)
  var frozen = false
  let provider = Jellyfin(config: pairing.config) { request in
    request.url?.path == "/Users/Me" ? (200, Data(identity.utf8)) : (403, Data())
  }
  await #expect(throws: MovieError.access) {
    try await DoctorineMovies.observe(
      pairing, queue: &queue, provider: provider,
      now: { start }, save: { frozen = $0.paused }, wait: { throw MovieError.unavailable })
  }
  #expect(frozen && queue.days.isEmpty)
  #expect(throws: MovieError.paused) { try queue.check(pairing) }
}

private func sample(
  _ second: Double, _ position: Double, session: String = "A",
  item: String = "one", paused: Bool = false
) -> Playback {
  Playback(
    session: session, movie: item, time: start.addingTimeInterval(second),
    paused: paused, position: position)
}

@Test func overnightAndConcurrentClientsCountTimeOnce() throws {
  var observation = Observation(zone: .gmt)
  var days: [String: Day] = [:]
  for second in [-5.0, 5.0] {
    let rows = [
      sample(second, 20 + second), sample(second, 20 + second, session: "B"),
      sample(second, 80 + second, session: "C", item: "two"),
    ]
    try observation.record(rows, at: start.addingTimeInterval(second), into: &days)
  }
  #expect(days.count == 2)
  for day in days.values {
    #expect(day.observedPlaybacks == 2 && day.seconds == 5 && day.offset == 0)
  }
}

@Test func ignoresSeeksPausesGapsAndHandoffUntilFreshProgress() throws {
  var observation = Observation(zone: .gmt)
  var days: [String: Day] = [:]
  for row in [
    sample(0, 300), sample(10, 310), sample(20, 800), sample(30, 0), sample(40, 10),
    sample(50, 20, paused: true), sample(60, 20), sample(70, 30, session: "B"),
    sample(80, 40, session: "B"), sample(150, 110, session: "B"),
  ] {
    try observation.record([row], at: row.time, into: &days)
  }
  #expect(days["1970-01-01"] == Day(offset: 0, observedPlaybacks: 1, seconds: 30, dirty: true))
}

@Test func noProgressIsUnavailable() throws {
  var observation = Observation(zone: .gmt)
  var days: [String: Day] = [:]
  try observation.record([], at: start, into: &days)
  try observation.record([sample(0, 4)], at: start, into: &days)
  try observation.record([sample(0, 4)], at: start.addingTimeInterval(10), into: &days)
  try observation.record(
    [sample(10, 14), sample(10, 90)], at: start.addingTimeInterval(20), into: &days)
  #expect(days.isEmpty)
}

@Test func delayedCheckInsUseThePlaybackDayAndOverlapsOnlyOnce() throws {
  var observation = Observation(zone: .gmt)
  var days: [String: Day] = [:]
  try observation.record(
    [sample(-8, 0), sample(-4, 10, session: "B")],
    at: start, into: &days)
  try observation.record(
    [sample(2, 10), sample(-4, 10, session: "B")],
    at: start.addingTimeInterval(10), into: &days)
  try observation.record(
    [sample(6, 20, session: "B")],
    at: start.addingTimeInterval(20), into: &days)
  #expect(days["1969-12-31"] == Day(offset: 0, observedPlaybacks: 1, seconds: 8, dirty: true))
  #expect(days["1970-01-01"] == Day(offset: 0, observedPlaybacks: 1, seconds: 6, dirty: true))
}

@Test func sameDayRestartHandoffAndLostReceipt() async throws {
  let pairing = try fixture()
  let day = "1970-01-01"
  var queue = Queue(pairing)
  var observer = Observation(zone: .gmt)
  for row in [
    sample(0, 0, item: movie), sample(10, 10, item: movie),
    sample(15, 10, item: movie, paused: true),
    sample(20, 10, item: movie), sample(30, 20, item: movie),
  ] {
    try observer.record([row], at: row.time, into: &queue.days)
  }
  #expect(queue.days[day]?.observedPlaybacks == 1)
  #expect(queue.days[day]?.seconds == 20)

  let saved = try JSONEncoder().encode(queue)
  #expect(!String(decoding: saved, as: UTF8.self).contains(movie))
  queue = try JSONDecoder().decode(Queue.self, from: saved)
  observer = Observation(zone: .gmt)

  // The new client reports a stale baseline at 25. The observer resumed at 40.
  let reports: [(Double, [Playback])] = [
    (40, [sample(25, 20, session: "B", item: movie)]),
    (
      50,
      [
        sample(50, 45, session: "B", item: movie),
        sample(45, 40, session: "C", item: movie),
      ]
    ),
    (60, [sample(55, 50, session: "C", item: movie)]),
    (120, [sample(120, 115, session: "C", item: movie)]),
    (130, [sample(130, 125, session: "C", item: movie)]),
  ]
  for (poll, rows) in reports {
    try observer.record(rows, at: start.addingTimeInterval(poll), into: &queue.days)
  }
  // [0,10) + [20,30) + union([40,50), [45,55)) + [120,130)
  #expect(queue.days[day]?.observedPlaybacks == 2)
  #expect(queue.days[day]?.seconds == 45)
  #expect(try queue.preview().contains("2 observed playbacks · 45 s · partial"))

  var disk = Data()
  var committed = Data()
  func save(_ value: Queue) throws { disk = try JSONEncoder().encode(value) }
  await #expect(throws: MovieError.offline) {
    try await queue.sync(pairing, now: start.addingTimeInterval(131), save: save) { body, _, _ in
      committed = body
      return (0, nil)
    }
  }
  let batch = try JSONDecoder().decode(Batch.self, from: committed)
  let contract = URL(fileURLWithPath: #filePath).resolvingSymlinksInPath()
    .deletingLastPathComponent()
    .appendingPathComponent("../../../src/routes/journal/movies.fixture.json").standardizedFileURL
  let expected = try JSONSerialization.jsonObject(with: Data(contentsOf: contract)) as? NSDictionary
  let actual = try JSONSerialization.jsonObject(with: committed) as? NSDictionary
  #expect(expected != nil && actual == expected)
  let item = try #require(batch.aggregates.first)
  #expect(item.day == day && item.coverage == "partial")
  #expect(item.values["movies"] == 2)
  #expect(item.values["watching_seconds"] == 45)
  #expect(!String(decoding: committed, as: UTF8.self).contains(movie))
  var retry = try JSONDecoder().decode(Queue.self, from: disk)
  #expect(
    try retry.preview().contains("Unconfirmed \(day) · 2 observed playbacks · 45 s · partial"))
  let acknowledged = try await retry.sync(pairing, now: start.addingTimeInterval(192), save: save) {
    body, _, _ in
    guard body == committed else { return (409, nil) }
    return (200, batch.cursor + 1)
  }
  #expect(acknowledged)
  let restored = try JSONDecoder().decode(Queue.self, from: disk)
  #expect(restored.cursor == 1 && restored.pending == nil)
  #expect(restored.days[day]?.revision == 1 && restored.days[day]?.dirty == false)
  #expect(restored.days[day]?.observedPlaybacks == 2)
  #expect(restored.days[day]?.seconds == 45)
}
