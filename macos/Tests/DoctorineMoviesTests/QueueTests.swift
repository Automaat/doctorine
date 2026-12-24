import DoctorineSync
import Foundation
import Security
import Testing

@testable import DoctorineMovies

private let day = "1970-01-01"
private let later = start.addingTimeInterval(61)

private func unsent(_ pairing: Pairing) -> Queue {
  var queue = Queue(pairing)
  queue.days[day] = Day(offset: 0, observedPlaybacks: 1, seconds: 27, dirty: true)
  return queue
}

@Test func offlineReplayPreservesBytesUntilReceiptAndUpdatesLaterObservations() async throws {
  let pairing = try fixture()
  var queue = unsent(pairing)
  var disk = Data()
  func save(_ value: Queue) throws { disk = try JSONEncoder().encode(value) }
  var first = Data()
  await #expect(throws: MovieError.offline) {
    try await queue.sync(pairing, now: start, save: save) { body, url, key in
      #expect(url == pairing.config.doctorine && key == pairing.config.key)
      #expect((try? JSONDecoder().decode(Queue.self, from: disk))?.pending == body)
      first = body
      return (0, nil)
    }
  }
  let batch = try JSONDecoder().decode(Batch.self, from: first)
  #expect(batch.accountID == 1 && batch.cursor == 0)
  #expect(batch.aggregates.count == 1)
  let item = try #require(batch.aggregates.first)
  #expect(item.family == "movies" && item.coverage == "partial" && item.revision == 1)
  #expect(item.values == ["movies": 1, "watching_seconds": 27])
  var restored = try JSONDecoder().decode(Queue.self, from: disk)
  restored.days[day]?.seconds = 45
  #expect(try restored.preview().contains("Unconfirmed"))
  await #expect(throws: MovieError.offline) {
    try await restored.sync(pairing, now: start, save: save) { _, _, _ in
      Issue.record("Ignored retry delay")
      return (200, 1)
    }
  }
  let sent = try await restored.sync(pairing, now: later, save: save) { body, _, _ in
    #expect(body == first)
    return (200, 1)
  }
  #expect(sent)
  #expect(restored.pending == nil && restored.cursor == 1)
  #expect(restored.days[day]?.dirty == true)
  let updated = try await restored.sync(pairing, now: later, save: save) { body, _, _ in
    let next = try? JSONDecoder().decode(Batch.self, from: body)
    #expect(next?.cursor == 1 && next?.aggregates.first?.revision == 2)
    #expect(next?.aggregates.first?.values["watching_seconds"] == 45)
    return (200, 2)
  }
  #expect(updated && restored.cursor == 2 && restored.days[day]?.dirty == false)
  let idle = try await restored.sync(pairing, now: later, save: save) { _, _, _ in
    Issue.record("Repeated unchanged totals")
    return (200, 3)
  }
  #expect(!idle)
}

@Test func replacementGrantsAndWrongReceiptsDoNotAdvanceCursor() async throws {
  let pairing = try fixture()
  var queue = unsent(pairing)
  for other in [try fixture(), try fixture(account: 7), try fixture(consent: 5)] {
    #expect(throws: MovieError.paused) { try queue.check(other) }
  }
  await #expect(throws: MovieError.offline) {
    try await queue.sync(pairing, now: start, save: { _ in }, send: { _, _, _ in (200, 2) })
  }
  #expect(queue.pending != nil && queue.cursor == 0)
}

@Test func deniedRequestPausesCollectionAndUpload() async throws {
  let pairing = try fixture()
  for code in [401, 403] {
    var queue = unsent(pairing)
    var saved = queue
    await #expect(throws: MovieError.access) {
      try await queue.sync(
        pairing, now: start, save: { saved = $0 }, send: { _, _, _ in (code, nil) })
    }
    #expect(saved.paused && saved.pending != nil && saved.cursor == 0)
    #expect(throws: MovieError.paused) { try saved.check(pairing) }
  }
}

@Test func conflictRequiresConfirmedCursorAndIsolatesOnlyAffectedDay() async throws {
  let pairing = try fixture()
  var queue = unsent(pairing)
  let other = "1970-01-02"
  queue.days[other] = queue.days[day]
  var legacy = queue
  legacy.conflicts.insert(day)
  legacy = try JSONDecoder().decode(Queue.self, from: JSONEncoder().encode(legacy))
  try legacy.review(confirmedCursor: 0)
  #expect(throws: MovieError.conflict) {
    try legacy.review(confirmedCursor: 0, retry: day) { _ in true }
  }
  #expect(legacy.pending == nil && legacy.conflicts == [day])
  await #expect(throws: MovieError.conflict) {
    try await queue.sync(pairing, now: start, save: { _ in }, send: { _, _, _ in (409, nil) })
  }
  #expect(throws: MovieError.conflict) { try queue.quarantine(confirmedCursor: 4) }
  try queue.quarantine(confirmedCursor: 0)
  queue = try JSONDecoder().decode(Queue.self, from: JSONEncoder().encode(queue))
  #expect(throws: MovieError.conflict) {
    try queue.review(confirmedCursor: 0, retry: day) { _ in true }
  }
  let sent = try await queue.sync(
    pairing, now: later, save: { _ in },
    send: { body, _, _ in
      let next = try? JSONDecoder().decode(Batch.self, from: body)
      #expect(next?.aggregates.first?.day == other)
      return (200, 1)
    })
  #expect(sent && queue.conflicts == [day])

  // Even an unchanged rejected snapshot cannot release a previously acknowledged day.
  queue.days[other]?.seconds = 58
  queue.days[other]?.dirty = true
  try queue.review(confirmedCursor: 1)
  await #expect(throws: MovieError.conflict) {
    try await queue.sync(pairing, now: later, save: { _ in }, send: { _, _, _ in (409, nil) })
  }
  try queue.quarantine(confirmedCursor: 1)
  queue = try JSONDecoder().decode(Queue.self, from: JSONEncoder().encode(queue))
  #expect(queue.pending == nil && queue.days[other]?.revision == 1)
  #expect(throws: MovieError.conflict) {
    try queue.review(confirmedCursor: 1, retry: other) { _ in true }
  }
  #expect(queue.pending == nil && queue.conflicts == [day, other])
}

@Test(arguments: [0, 1])
func reversibleSelectionAfterMovieConflict(server: Int) async throws {
  let pairing = try fixture()
  let other = "1970-01-02"
  let wrong = 1 - server
  var queue = unsent(pairing)
  queue.days[other] = Day(offset: 0, observedPlaybacks: 2, seconds: 45, dirty: true)
  var disk = Data()
  func save(_ value: Queue) throws { disk = try JSONEncoder().encode(value) }
  func restart() throws -> Queue { try JSONDecoder().decode(Queue.self, from: disk) }

  // At server cursor 1 the first request committed, lost its response, then hit an owner edit.
  if server == 1 {
    await #expect(throws: MovieError.offline) {
      try await queue.sync(pairing, now: start, save: save) { _, _, _ in (0, nil) }
    }
    queue = try restart()
    #expect(throws: MovieError.conflict) { try queue.quarantine(confirmedCursor: server) }
  }
  let uncertain = queue.pending
  await #expect(throws: MovieError.conflict) {
    try await queue.sync(pairing, now: later, save: save) { body, _, _ in
      if let uncertain { #expect(body == uncertain) }
      return (409, nil)
    }
  }
  queue = try restart()
  try queue.quarantine(confirmedCursor: wrong)
  queue.days[day]?.seconds = 60
  try save(queue)
  queue = try restart()
  #expect(queue.cursor == 0 && queue.selectedCursor == wrong)
  var corrected = queue
  try corrected.review(confirmedCursor: server)
  #expect(corrected.cursor == 0 && corrected.selectedCursor == server)
  #expect(corrected.conflicts == [day])

  // Also allow correction after the wrong cursor has already rejected the unrelated day.
  await #expect(throws: MovieError.conflict) {
    try await queue.sync(pairing, now: later, save: save) { body, _, _ in
      let request = try? JSONDecoder().decode(Batch.self, from: body)
      #expect(request?.cursor == wrong)
      #expect(request?.aggregates.first?.day == other)
      return (409, nil)
    }
  }
  queue = try restart()
  #expect(throws: MovieError.conflict) { try queue.quarantine(confirmedCursor: 2) }
  try queue.quarantine(confirmedCursor: server)
  try save(queue)
  queue = try restart()
  #expect(queue.conflicts == [day, other])
  #expect(queue.pending == nil && queue.days[day]?.seconds == 60)
  #expect(throws: MovieError.conflict) {
    try queue.review(confirmedCursor: server, retry: day) { _ in true }
  }

  // Isolate the edit check using a hold that otherwise qualifies for retry.
  var edited = queue
  edited.days[other]?.seconds = 90
  edited = try JSONDecoder().decode(Queue.self, from: JSONEncoder().encode(edited))
  #expect(edited.pending == nil)
  #expect(throws: MovieError.conflict) {
    try edited.review(confirmedCursor: server, retry: other) { _ in true }
  }
  #expect(edited.pending == nil && edited.conflicts == [day, other])
  #expect(edited.days[other]?.seconds == 90 && edited.cursor == 0)
  #expect(throws: MovieError.conflict) {
    try queue.review(confirmedCursor: -1, retry: other) { _ in true }
  }
  #expect(throws: MovieError.conflict) {
    try queue.review(confirmedCursor: wrong, retry: other) { _ in false }
  }
  #expect(
    queue.pending == nil && queue.selectedCursor == server && queue.conflicts == [day, other])
  try queue.review(confirmedCursor: server, retry: other) { item in
    item.day == other && item.revision == 1 && item.values["watching_seconds"] == 45
  }
  try save(queue)
  queue = try restart()
  let retry = try #require(queue.pending)
  let batch = try JSONDecoder().decode(Batch.self, from: retry)
  #expect(batch.cursor == server && batch.aggregates.count == 1)
  #expect(batch.aggregates.first?.day == other && batch.aggregates.first?.revision == 1)
  #expect(batch.aggregates.first?.coverage == "partial")
  #expect(batch.aggregates.first?.values == ["movies": 2, "watching_seconds": 45])
  #expect(throws: MovieError.conflict) {
    try queue.review(confirmedCursor: wrong, retry: day) { _ in true }
  }
  let replacement = try fixture()
  #expect(throws: MovieError.paused) { try queue.check(replacement) }
  for status in [401, 403] {
    var denied = queue
    var deniedDisk = Data()
    func saveDenied(_ value: Queue) throws { deniedDisk = try JSONEncoder().encode(value) }
    await #expect(throws: MovieError.access) {
      try await denied.sync(pairing, now: later, save: saveDenied) { _, _, _ in (status, nil) }
    }
    denied = try JSONDecoder().decode(Queue.self, from: deniedDisk)
    #expect(throws: MovieError.paused) { try denied.check(pairing) }
    #expect(throws: MovieError.conflict) { try denied.quarantine(confirmedCursor: server) }
    #expect(throws: MovieError.conflict) {
      try denied.review(confirmedCursor: server, retry: day) { _ in true }
    }
  }

  await #expect(throws: MovieError.offline) {
    try await queue.sync(pairing, now: later, save: save) { body, _, _ in
      #expect(body == retry)
      return (0, nil)
    }
  }
  queue = try restart()
  #expect(queue.cursor == 0 && queue.pending == retry)
  #expect(throws: MovieError.conflict) { try queue.quarantine(confirmedCursor: wrong) }
  #expect(throws: MovieError.conflict) { try queue.review(confirmedCursor: wrong) }
  var retryAt = later.addingTimeInterval(60)
  if server == 1 {
    let corrected = later.addingTimeInterval(-3600)
    await #expect(throws: MovieError.offline) {
      try await queue.sync(pairing, now: corrected, save: save) { body, _, _ in
        #expect(body == retry)
        return (503, nil)
      }
    }
    queue = try restart()
    retryAt = corrected.addingTimeInterval(60)
    #expect(queue.retryAfter == retryAt && queue.pending == retry)
    #expect(queue.cursor == 0 && queue.selectedCursor == server)
    for elapsed in [0.0, 59.0] {
      await #expect(throws: MovieError.offline) {
        try await queue.sync(pairing, now: corrected.addingTimeInterval(elapsed), save: save) {
          _, _, _ in
          Issue.record("Retried before the corrected deadline")
          return (200, server + 1)
        }
      }
    }
  }
  let sent = try await queue.sync(pairing, now: retryAt, save: save) {
    body, _, _ in
    #expect(body == retry)
    return (200, server + 1)
  }
  queue = try restart()
  #expect(sent && queue.cursor == server + 1 && queue.selectedCursor == nil)
  #expect(queue.days[other]?.revision == 1 && queue.days[other]?.dirty == false)
  #expect(queue.conflicts == [day] && queue.days[day]?.dirty == true)
  #expect(queue.days[day]?.seconds == 60 && queue.days[day]?.revision == 0)
  #expect(throws: MovieError.conflict) {
    try queue.review(confirmedCursor: server + 1, retry: other) { _ in true }
  }
  let repeated = try await queue.sync(pairing, now: .distantFuture, save: save) { _, _, _ in
    Issue.record("Sent a held edit or repeated an acknowledged day")
    return (200, server + 2)
  }
  #expect(!repeated)
}

@Test func invalidMovieRequestDoesNotEnableCursorSelection() async throws {
  let pairing = try fixture()
  var queue = unsent(pairing)
  var saved = queue
  await #expect(throws: MovieError.rejected) {
    try await queue.sync(
      pairing, now: start, save: { saved = $0 }, send: { _, _, _ in (400, nil) })
  }
  #expect(saved.cursor == 0 && saved.selectedCursor == nil && saved.pending != nil)
  #expect(saved.pendingStop == .rejected && saved.conflicts.isEmpty)
  #expect(throws: MovieError.conflict) { try saved.quarantine(confirmedCursor: 1) }
  #expect(throws: MovieError.conflict) {
    try saved.review(confirmedCursor: 1, retry: day) { _ in true }
  }
}

@Test func failedSaveNeverSendsAndRemovalTargetsOnlyMovieEntries() async throws {
  let pairing = try fixture()
  var queue = unsent(pairing)
  await #expect(throws: MovieError.storage) {
    try await queue.sync(
      pairing, now: start, save: { _ in throw MovieError.storage },
      send: { _, _, _ in
        Issue.record("Unpersisted request sent")
        return (200, 1)
      })
  }
  var removed: [String] = []
  try Storage.remove { query in
    let attributes = query as NSDictionary
    #expect(attributes[kSecAttrService] as? String == "DoctorineMovies.v1")
    removed.append(attributes[kSecAttrAccount] as? String ?? "")
    return removed.count == 1 ? errSecSuccess : errSecItemNotFound
  }
  #expect(removed == ["pairing", "queue"])
}
