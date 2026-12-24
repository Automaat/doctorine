import DoctorineSync
import Foundation
import Testing

@testable import DoctorineMusic

private let header =
  "Event Type,Event Start Timestamp,Event End Timestamp,Play Duration Milliseconds,End Reason Type,Song Name,Apple ID Number"
private let records = """
  \(header)
  PLAY_END,2026-03-15T12:00:00Z,2026-03-15T12:01:00Z,60000,NATURAL_END_OF_TRACK,"Example, title",123
  PLAY_END,2026-03-15T12:00:30.000Z,2026-03-15T12:01:30Z,60000,TRACK_SKIPPED_FORWARDS,Other,123
  PLAY_END,2026-03-15T12:01:30Z,2026-03-15T12:02:05Z,35000,NATURAL_END_OF_TRACK,Example,123
  PLAY_START,2026-03-15T12:03:00Z,,,,Other,123
  """
private let utc = TimeZone(secondsFromGMT: 0)!
private let origin = URL(string: "https://example.invalid")!

@Test func exportToPanel() throws {
  var listening = Listening(zone: utc)
  try listening.read(Data(records.utf8))
  try listening.read(Data(records.utf8))
  let totals = try listening.preview()
  #expect(totals.count == 1)
  let grant = Grant(origin: origin, account: 7, client: 2, consent: 1)
  var queue = MusicQueue(grant: grant)
  try queue.enqueue(totals[0])
  let body = try queue.next(for: grant)
  let fixture = URL(fileURLWithPath: #filePath).resolvingSymlinksInPath()
    .deletingLastPathComponent()
    .appendingPathComponent("../../../src/routes/journal/music.fixture.json").standardizedFileURL
  let expected = try JSONSerialization.jsonObject(with: Data(contentsOf: fixture)) as? NSDictionary
  let actual = try JSONSerialization.jsonObject(with: body) as? NSDictionary
  #expect(expected != nil && actual == expected)
}

@Test func unknownZeroAndMidnight() throws {
  var listening = Listening(zone: TimeZone(secondsFromGMT: 3600)!)
  let data = """
    \(header)
    PLAY_END,2026-03-01T10:00:00Z,,,NATURAL_END_OF_TRACK,Example,1
    PLAY_END,2026-03-02T10:00:00Z,2026-03-02T10:00:00Z,0,TRACK_SKIPPED_BACKWARDS,Example,1
    PLAY_END,2026-03-03T22:59:50Z,2026-03-03T23:00:05Z,15000,NATURAL_END_OF_TRACK,Example,1
    """
  try listening.read(Data(data.utf8))
  let days = try listening.preview()
  #expect(days.count == 4)
  #expect(days[0].values["listening_seconds"] == nil)
  #expect(days[1].values == ["plays": 0, "skips": 1, "listening_seconds": 0])
  #expect(days[2].values["listening_seconds"] == 10)
  #expect(days[3] == MusicDay(day: "2026-03-04", offset: 60, values: ["listening_seconds": 5]))
}

@Test func mixedUnknownDuration() throws {
  var listening = Listening(zone: utc)
  let skips = """
    \(header)
    PLAY_END,2026-03-01T10:00:00Z,,0,TRACK_SKIPPED_BACKWARDS,Example,1
    PLAY_END,2026-03-02T10:00:00Z,,0,TRACK_SKIPPED_BACKWARDS,Example,1
    PLAY_END,2026-03-03T10:00:00Z,,0,TRACK_SKIPPED_BACKWARDS,Example,1
    PLAY_END,2026-03-04T10:00:00Z,,0,TRACK_SKIPPED_BACKWARDS,Example,1
    """
  let events = """
    \(header)
    PLAY_END,2026-03-01T11:00:00Z,,,NATURAL_END_OF_TRACK,Example,1
    PLAY_END,2026-03-02T23:59:00Z,2026-03-03T00:01:00Z,90000,PAUSED,Example,1
    PLAY_END,2026-03-05T11:00:00Z,2026-03-05T11:00:02Z,2000,NATURAL_END_OF_TRACK,Example,1
    PLAY_END,2026-03-05T23:59:00Z,2026-03-06T00:01:00Z,90000,PAUSED,Example,1
    """
  try listening.read(Data(events.utf8))
  try listening.read(Data(skips.utf8))
  let days = try listening.preview()
  #expect(days.map { $0.values["listening_seconds"] } == [nil, nil, nil, 0, 2])
  #expect(days[2].values == ["plays": 0, "skips": 1])
}

@Test func missingEndAcrossMidnight() throws {
  var listening = Listening(zone: utc)
  let data = """
    \(header)
    PLAY_END,2026-03-02T23:59:00Z,,120000,NATURAL_END_OF_TRACK,Example,1
    PLAY_END,2026-03-03T10:00:00Z,,0,TRACK_SKIPPED_BACKWARDS,Example,1
    PLAY_END,2026-03-04T23:59:00Z,,120000,NATURAL_END_OF_TRACK,Example,1
    PLAY_END,2026-03-05T10:00:00Z,2026-03-05T10:00:12Z,12000,NATURAL_END_OF_TRACK,Example,1
    PLAY_END,2026-03-06T23:59:00Z,,60000,NATURAL_END_OF_TRACK,Example,1
    PLAY_END,2026-03-07T10:00:00Z,,0,TRACK_SKIPPED_BACKWARDS,Example,1
    """
  try listening.read(Data(data.utf8))
  let days = try listening.preview()
  #expect(days.map { $0.values["listening_seconds"] } == [nil, nil, nil, 12, nil, 0])
  #expect(days[1].values == ["plays": 0, "skips": 1])
}

@Test func playbackDiscontinuities() throws {
  var playback = Playback()
  let positions: [Double?] = [1, 2, nil, 2, 3, 0, 1, 50, 51, nil]
  let start = Date(timeIntervalSince1970: 1_700_000_000)
  for (index, position) in positions.enumerated() {
    try playback.sample(at: start.addingTimeInterval(Double(index)), position: position)
  }
  let totals = try playback.listening.preview()
  #expect(totals.flatMap { $0.values.keys }.allSatisfy { $0 == "listening_seconds" })
  #expect(totals.reduce(0) { $0 + ($1.values["listening_seconds"] ?? 0) } == 4)
  let unavailable = Playback()
  #expect(throws: MusicError.unavailable) { try unavailable.listening.preview() }
}

@Test @MainActor func deniedObservation() async {
  await #expect(throws: MusicError.unavailable) {
    try await Playback.capture(seconds: 2) { throw MusicError.unavailable }
  }
}

@Test func interruptedHistory() throws {
  var listening = Listening(zone: utc)
  let data = """
    \(header)
    PLAY_END,2026-03-01T10:00:00Z,2026-03-01T10:05:00Z,95000,PAUSED,Example,1
    PLAY_END,2026-03-01T10:01:00Z,2026-03-01T10:02:00Z,60000,PAUSED,Other,2
    PLAY_END,2026-03-01T11:00:00Z,2026-03-01T11:02:00Z,90000,PAUSED,Other,2
    PLAY_END,2026-03-02T23:59:00Z,2026-03-03T00:01:00Z,90000,PAUSED,Example,1
    """
  try listening.read(Data(data.utf8))
  let days = try listening.preview()
  #expect(days.count == 2)
  #expect(days[0].values["listening_seconds"] == 185)
  #expect(days[1].values["listening_seconds"] == nil)
}

@Test func restartAndCorrection() throws {
  let grant = Grant(origin: origin, account: 7, client: 2, consent: 1)
  var queue = MusicQueue(grant: grant)
  let day = MusicDay(day: "2026-03-01", offset: 0, values: ["plays": 2])
  try queue.enqueue(day)
  let body = try queue.next(for: grant)
  let now = Date()
  try queue.receive(status: 0, receipt: nil, now: now)
  let disk = try JSONEncoder().encode(queue)
  queue = try JSONDecoder().decode(MusicQueue.self, from: disk)
  #expect(throws: MusicError.retry) { try queue.next(for: grant, now: now) }
  let retry = try queue.next(for: grant, now: now.addingTimeInterval(61))
  #expect(body == retry)
  try queue.receive(status: 200, receipt: 2, now: now)
  #expect(queue.cursor == 0 && queue.pending == body)
  try queue.receive(status: 200, receipt: 1)
  try queue.enqueue(day)
  #expect(queue.pending == nil)
  try queue.enqueue(MusicDay(day: day.day, offset: 0, values: ["plays": 1]))
  let next = try JSONDecoder().decode(Batch.self, from: queue.next(for: grant))
  #expect(next.cursor == 1 && next.aggregates[0].revision == 2)
  #expect(queue.previous(day.day) == day)
  try queue.receive(status: 200, receipt: 2)
  queue = try JSONDecoder().decode(MusicQueue.self, from: JSONEncoder().encode(queue))
  try queue.enqueue(day)
  let restored = try JSONDecoder().decode(Batch.self, from: queue.next(for: grant))
  #expect(restored.cursor == 2 && restored.aggregates[0].revision == 3)
}

@Test func wrongPairingAndDenial() throws {
  let grant = Grant(origin: origin, account: 7, client: 2, consent: 1)
  for status in [400, 401, 403, 409] {
    var queue = MusicQueue(grant: grant)
    try queue.enqueue(MusicDay(day: "2026-03-01", offset: 0, values: ["plays": 1]))
    let other = Grant(origin: origin, account: 8, client: 2, consent: 1)
    #expect(throws: MusicError.unpaired) { try queue.next(for: other) }
    try queue.receive(status: status, receipt: nil)
    #expect(throws: MusicError.paused) { try queue.next(for: grant) }
    #expect(throws: MusicError.paused) {
      try queue.enqueue(MusicDay(day: "2026-03-02", offset: 0, values: ["plays": 2]))
    }
  }
}

@Test func recoveryAfterLostReceipt() throws {
  let grant = Grant(origin: origin, account: 7, client: 2, consent: 1)
  var queue = MusicQueue(grant: grant)
  let original = MusicDay(day: "2026-03-01", offset: 60, values: ["plays": 1])
  let corrected = MusicDay(day: original.day, offset: 60, values: ["plays": 2])
  let later = MusicDay(day: original.day, offset: 60, values: ["plays": 3])
  try queue.enqueue(original)
  try queue.receive(status: 200, receipt: 1)
  try queue.enqueue(corrected)
  let bytes = try queue.next(for: grant)
  let now = Date()
  try queue.receive(status: 0, receipt: nil, now: now)
  #expect(throws: MusicError.paused) { try queue.recover(serverCursor: 2) { _ in } }
  let retry = try queue.next(for: grant, now: now.addingTimeInterval(61))
  #expect(retry == bytes)
  try queue.receive(status: 409, receipt: nil)
  #expect(queue.cursor == 1 && queue.stopped == 409 && queue.pending == bytes)
  try MusicCommand.recover(&queue, serverCursor: 2) { prompt in
    #expect(prompt.contains("Select upload cursor 2") && prompt.contains("Last receipt stays at 1"))
    #expect(prompt.contains("may have committed"))
    #expect(prompt.contains(original.day) && prompt.contains("Hold revision 2"))
  }
  #expect(queue.previous(original.day) == original)
  try queue.enqueue(later)
  try queue.enqueue(original)
  queue = try JSONDecoder().decode(MusicQueue.self, from: JSONEncoder().encode(queue))
  #expect(queue.conflicts[original.day]?.request == bytes)
  #expect(queue.conflicts[original.day]?.later == [later, original])
  #expect(queue.pending == nil && queue.retryAfter == nil)
  let other = MusicDay(day: "2026-03-02", offset: 60, values: ["plays": 4])
  try queue.enqueue(other)
  let fresh = try JSONDecoder().decode(Batch.self, from: queue.next(for: grant))
  #expect(fresh.cursor == 2 && fresh.aggregates.count == 1)
  #expect(fresh.aggregates[0].day == other.day && fresh.aggregates[0].revision == 1)
  try queue.receive(status: 200, receipt: 3)
  try queue.enqueue(other)
  #expect(queue.cursor == 3 && queue.pending == nil)
  #expect(queue.previous(other.day) == other && queue.previous(original.day) == original)
  #expect(queue.conflicts[original.day]?.request == bytes)
}

@Test func recoveryAtUnchangedCursor() throws {
  let grant = Grant(origin: origin, account: 7, client: 2, consent: 1)
  var queue = MusicQueue(grant: grant)
  let other = MusicDay(day: "2026-03-02", offset: 0, values: ["plays": 1])
  try queue.enqueue(other)
  try queue.receive(status: 200, receipt: 1)
  let day = MusicDay(day: "2026-03-01", offset: 0, values: ["skips": 1])
  try queue.enqueue(day)
  let bytes = try queue.next(for: grant)
  try queue.receive(status: 409, receipt: nil)
  for cursor in [0, 3] {
    #expect(throws: MusicError.paused) {
      try queue.recover(serverCursor: cursor) { _ in throw MusicError.cancelled }
    }
  }
  #expect(throws: MusicError.cancelled) {
    try MusicCommand.recover(&queue, serverCursor: 1) { prompt in
      #expect(prompt.contains("Select upload cursor 1") && prompt.contains("Settings"))
      throw MusicError.cancelled
    }
  }
  #expect(queue.pending == bytes && queue.stopped == 409 && queue.conflicts.isEmpty)
  try MusicCommand.recover(&queue, serverCursor: 1) { _ in }
  let later = MusicDay(day: day.day, offset: 0, values: ["skips": 3])
  try queue.enqueue(later)
  queue = try JSONDecoder().decode(MusicQueue.self, from: JSONEncoder().encode(queue))
  #expect(queue.conflicts[day.day]?.later == [later])
  #expect(queue.previous(day.day) == nil && queue.conflicts[day.day]?.request == bytes)
  let correction = MusicDay(day: other.day, offset: 0, values: ["plays": 2])
  try queue.enqueue(correction)
  let batch = try JSONDecoder().decode(Batch.self, from: queue.next(for: grant))
  #expect(batch.cursor == 1 && batch.aggregates[0].revision == 2)
  #expect(batch.aggregates[0].day == other.day)
  try queue.receive(status: 200, receipt: 2)
  try queue.enqueue(correction)
  #expect(queue.cursor == 2 && queue.pending == nil)
  #expect(queue.conflicts[day.day]?.request == bytes)
}

@Test(arguments: [0, 1])
func reversibleMusicCursor(server: Int) throws {
  func restored(_ queue: MusicQueue) throws -> MusicQueue {
    try JSONDecoder().decode(MusicQueue.self, from: JSONEncoder().encode(queue))
  }

  let grant = Grant(origin: origin, account: 7, client: 2, consent: 1)
  let first = MusicDay(day: "2026-03-01", offset: 60, values: ["plays": 2])
  let edit = MusicDay(day: first.day, offset: 60, values: ["plays": 4])
  let other = MusicDay(day: "2026-03-02", offset: 60, values: ["skips": 1])
  let wrong = 1 - server
  let now = Date(timeIntervalSinceReferenceDate: 750_000_000)
  var queue = MusicQueue(grant: grant)
  try queue.enqueue(first)
  let original = try queue.next(for: grant)
  if server == 1 {
    // A lost receipt followed by an owner edit invalidates the exact replay.
    try queue.receive(status: 0, receipt: nil, now: now)
    let replay = try queue.next(for: grant, now: now.addingTimeInterval(61))
    #expect(replay == original)
  }
  try queue.receive(status: 409, receipt: nil)
  try queue.recover(serverCursor: wrong) { _ in }
  try queue.enqueue(edit)
  queue = try restored(queue)
  #expect(queue.cursor == 0 && queue.uploadCursor == wrong)

  var corrected = queue
  try MusicCommand.review(&corrected, serverCursor: server, retry: nil) { prompt in
    #expect(prompt.contains("change only the upload cursor"))
  }
  corrected = try restored(corrected)
  #expect(corrected.cursor == 0 && corrected.uploadCursor == server)
  #expect(corrected.conflicts[first.day]?.request == original && corrected.pending == nil)

  // The operator notices the mistake only after another day gets a 409.
  try queue.enqueue(other)
  let rejected = try JSONDecoder().decode(Batch.self, from: queue.next(for: grant))
  #expect(rejected.cursor == wrong)
  try queue.receive(status: 409, receipt: nil)
  #expect(throws: MusicError.paused) { try queue.recover(serverCursor: 2) { _ in } }
  try queue.recover(serverCursor: server) { _ in }
  queue = try restored(queue)
  #expect(queue.conflicts.count == 2 && queue.cursor == 0)
  for invalid in [-1, 2] {
    #expect(throws: MusicError.paused) {
      try queue.review(serverCursor: invalid, retry: other.day) { _ in }
    }
  }
  #expect(throws: MusicError.paused) {
    try queue.review(serverCursor: server, retry: first.day) { _ in }
  }
  #expect(throws: MusicError.cancelled) {
    try queue.review(serverCursor: server, retry: other.day) { _ in throw MusicError.cancelled }
  }
  #expect(queue.pending == nil && queue.conflicts.count == 2)
  try MusicCommand.review(&queue, serverCursor: server, retry: other.day) { prompt in
    #expect(prompt.contains(other.day) && prompt.contains("revision 1"))
  }
  queue = try restored(queue)
  let retry = try queue.next(for: grant)
  let batch = try JSONDecoder().decode(Batch.self, from: retry)
  #expect(batch.cursor == server && batch.aggregates.count == 1)
  #expect(batch.aggregates[0].day == other.day && batch.aggregates[0].values == other.values)
  #expect(batch.aggregates[0].revision == rejected.aggregates[0].revision)
  try queue.receive(status: 0, receipt: nil, now: now)
  queue = try restored(queue)
  #expect(throws: MusicError.paused) { try queue.review(serverCursor: wrong) { _ in } }
  let retryTime = now.addingTimeInterval(server == 0 ? 60 : -3600)
  let exact = try queue.next(for: grant, now: retryTime)
  #expect(exact == retry && queue.cursor == 0 && queue.uploadCursor == server)
  for status in [401, 403] {
    var denied = queue
    try denied.receive(status: status, receipt: nil, now: retryTime)
    denied = try restored(denied)
    #expect(throws: MusicError.paused) { try denied.review(serverCursor: server) { _ in } }
    #expect(throws: MusicError.paused) { try denied.next(for: grant, now: retryTime) }
    #expect(denied.pending == retry && denied.cursor == 0)
  }
  try queue.receive(status: 200, receipt: server + 1, now: retryTime)
  try queue.enqueue(other)
  #expect(queue.cursor == server + 1 && queue.selectedCursor == nil && queue.pending == nil)
  #expect(queue.previous(other.day) == other && queue.previous(first.day) == nil)
  #expect(
    queue.conflicts[first.day]?.request == original && queue.conflicts[first.day]?.later == [edit])
  #expect(throws: MusicError.paused) {
    try queue.review(serverCursor: server + 1, retry: other.day) { _ in }
  }
}

@Test func heldReimport() throws {
  let grant = Grant(origin: origin, account: 7, client: 2, consent: 1)
  var queue = MusicQueue(grant: grant)
  let saved = MusicDay(day: "2026-03-01", offset: 0, values: ["plays": 1])
  let first = MusicDay(day: "2026-03-02", offset: 0, values: ["plays": 2])
  let other = MusicDay(day: "2026-03-03", offset: 0, values: ["plays": 3])
  try queue.enqueue(saved)
  try queue.receive(status: 200, receipt: 1)
  try queue.enqueue(first)
  try queue.receive(status: 409, receipt: nil)
  try queue.recover(serverCursor: 2) { _ in }
  try queue.enqueue(first)
  #expect(queue.conflicts[first.day]?.later.isEmpty == true)
  #expect(throws: MusicError.paused) {
    try queue.review(serverCursor: 1, retry: first.day) { _ in }
  }

  try queue.enqueue(MusicDay(day: saved.day, offset: 0, values: ["plays": 4]))
  try queue.receive(status: 409, receipt: nil)
  try queue.recover(serverCursor: 2) { _ in }
  #expect(throws: MusicError.paused) {
    try queue.review(serverCursor: 1, retry: saved.day) { _ in }
  }

  try queue.enqueue(other)
  let request = queue.pending
  try queue.receive(status: 409, receipt: nil)
  try queue.recover(serverCursor: 1) { _ in }
  try queue.enqueue(other)
  queue = try JSONDecoder().decode(MusicQueue.self, from: JSONEncoder().encode(queue))
  #expect(queue.pending == nil && queue.conflicts[other.day]?.later.isEmpty == true)

  var changed = queue
  let edit = MusicDay(day: other.day, offset: 60, values: other.values)
  try changed.enqueue(edit)
  try changed.enqueue(edit)
  changed = try JSONDecoder().decode(MusicQueue.self, from: JSONEncoder().encode(changed))
  #expect(throws: MusicError.paused) {
    try changed.review(serverCursor: 1, retry: other.day) { _ in }
  }
  #expect(changed.pending == nil && changed.conflicts[other.day]?.request == request)
  #expect(changed.conflicts[other.day]?.later == [edit])

  try MusicCommand.review(&queue, serverCursor: 1, retry: other.day) { prompt in
    #expect(prompt.contains("no saved or withdrawn record"))
  }
  let batch = try JSONDecoder().decode(Batch.self, from: queue.next(for: grant))
  #expect(batch.cursor == 1 && batch.aggregates.count == 1)
  #expect(batch.aggregates[0].day == other.day && batch.aggregates[0].revision == 1)
  try queue.receive(status: 200, receipt: 2)
  try queue.enqueue(other)
  #expect(queue.pending == nil && queue.previous(other.day) == other)
  #expect(Set(queue.conflicts.keys) == [first.day, saved.day])
}

@Test func recoveryRequiresConflict() throws {
  let grant = Grant(origin: origin, account: 7, client: 2, consent: 1)
  for status in [400, 401, 403, 500] {
    var queue = MusicQueue(grant: grant)
    try queue.enqueue(MusicDay(day: "2026-03-01", offset: 0, values: ["plays": 1]))
    let bytes = queue.pending
    try queue.receive(status: status, receipt: nil)
    for cursor in [0, 1] {
      #expect(throws: MusicError.paused) {
        try queue.recover(serverCursor: cursor) { _ in throw MusicError.cancelled }
      }
    }
    #expect(queue.pending == bytes && queue.cursor == 0 && queue.conflicts.isEmpty)
    if status == 401 || status == 403 {
      queue = try JSONDecoder().decode(MusicQueue.self, from: JSONEncoder().encode(queue))
      #expect(throws: MusicError.paused) { try queue.next(for: grant) }
    }
  }
}

@Test func exclusiveStorage() throws {
  let folder = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
  defer { try? FileManager.default.removeItem(at: folder) }
  let storage = try Storage(directory: folder)
  defer { withExtendedLifetime(storage) {} }
  #expect(throws: MusicError.locked) { try Storage(directory: folder) }
  let grant = Grant(origin: origin, account: 7, client: 2, consent: 1)
  var queue = MusicQueue(grant: grant)
  try queue.enqueue(MusicDay(day: "2026-03-01", offset: 0, values: ["plays": 1]))
  try storage.save(queue)
  let file = try Data(contentsOf: folder.appendingPathComponent("music.json"))
  let restored = try JSONDecoder().decode(MusicQueue.self, from: file)
  #expect(restored.pending == queue.pending && restored.grant == grant)
}
