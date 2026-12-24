import DoctorineSync
import Foundation
import Testing

@testable import DoctorinePhotography

struct PhotographyTests {
  private func queue() -> PhotographyQueue {
    PhotographyQueue(
      origin: URL(string: "https://example.invalid")!, account: 7,
      client: 2, consentRevision: 3, binding: UUID())
  }

  private func fixture(_ name: String) throws -> Data {
    let root = URL(fileURLWithPath: #filePath).resolvingSymlinksInPath()
      .deletingLastPathComponent().deletingLastPathComponent()
      .deletingLastPathComponent().deletingLastPathComponent()
    return try Data(
      contentsOf: root.appendingPathComponent("lightroom/").appendingPathComponent(name))
  }

  @Test func testPluginPreviewToV1() throws {
    let lines = String(decoding: try fixture("preview.txt"), as: UTF8.self).split(separator: "\n")
    let days = try lines.map { try Photography(String($0)) }
    #expect(days[0].values == ["captures": 2, "inferred_seconds": 960])
    #expect(days[2].values == ["edits": 1])
    var state = queue()
    try state.enqueue(days[1])
    let request = try state.prepare(binding: state.binding)
    let aggregate =
      try JSONSerialization.jsonObject(with: fixture("aggregate.json")) as! NSDictionary
    let actual = try JSONSerialization.jsonObject(with: request) as! NSDictionary
    #expect(actual == (["account_id": 7, "cursor": 0, "aggregates": [aggregate]] as NSDictionary))
  }

  @Test func testUntrustedRows() {
    for row in [
      "cloud 2026-01-02 0 1 - -", "LRC1 2026-02-29 0 1 - -",
      "LRC1 2026-01-02 -841 1 - -", "LRC1 2026-01-02 0 1 0 10",
      "LRC1 2026-01-02 0 - - -", "LRC1 2026-01-02 0 100001 - -",
      "LRC1 2026-01-02 0 1 - 901", "LRC1 2026-01-02 0 1 - - extra",
    ] {
      #expect(throws: PhotographyError.self) { try Photography(row) }
    }
  }

  @Test func testOfflineAndLostReceipt() throws {
    var state = queue()
    let preview = try Photography("LRC1 2026-01-02 0 2 - 10")
    try state.enqueue(preview)
    #expect(!state.attempted)
    #expect(throws: PhotographyError.self) { try state.enqueue(preview) }
    #expect(throws: PhotographyError.self) { try state.prepare(binding: queue().binding) }
    let original = try state.prepare(binding: state.binding)
    let saved = try JSONEncoder().encode(state)
    var restored = try JSONDecoder().decode(PhotographyQueue.self, from: saved)
    #expect(restored.attempted)
    #expect(restored.client == 2)
    #expect(restored.consentRevision == 3)
    for status in [0, 503, 200] {
      restored.receive(status: status, receipt: 9)
      #expect(restored.cursor == 0)
      let retry = try restored.prepare(binding: restored.binding)
      #expect(retry == original)
    }
    restored.receive(status: 200, receipt: 1)
    #expect(restored.pending == nil)
    #expect(restored.cursor == 1)
    #expect(!restored.attempted)
    #expect(throws: PhotographyError.self) { try restored.prepare(binding: restored.binding) }
  }

  @Test func testPausedGrantOrConflictSurvivesRestart() throws {
    for status in [400, 401, 403, 409] {
      var state = queue()
      let preview = try Photography("LRC1 2026-01-02 0 2 - 10")
      try state.enqueue(preview)
      let original = try state.prepare(binding: state.binding)
      state.receive(status: status, receipt: nil)
      var restored = try JSONDecoder().decode(
        PhotographyQueue.self, from: JSONEncoder().encode(state))
      #expect(throws: PhotographyError.self) { try restored.prepare(binding: restored.binding) }
      #expect(throws: PhotographyError.self) { try restored.enqueue(preview) }
      #expect(restored.pending == original)
      #expect(restored.cursor == 0)
    }
  }

  private func restart(_ state: PhotographyQueue) throws -> PhotographyQueue {
    try JSONDecoder().decode(PhotographyQueue.self, from: JSONEncoder().encode(state))
  }

  @Test func sameDayReplacementUsesOnlyReceiptedRevisions() throws {
    var state = queue()
    let first = try Photography("LRC1 2026-01-02 0 2 - 10")
    let replacement = try Photography("LRC1 2026-01-02 0 3 1 30")
    try state.enqueue(first)
    _ = try state.prepare(binding: state.binding)
    state.receive(status: 200, receipt: 1)
    state = try restart(state)
    try state.enqueue(first)
    #expect(state.pending == nil)
    try state.enqueue(replacement)
    let request = try state.prepare(binding: state.binding)
    let batch = try JSONDecoder().decode(Batch.self, from: request)
    #expect(batch.cursor == 1)
    #expect(batch.aggregates.first?.revision == 2)
    #expect(batch.aggregates.first?.values == replacement.values)
    state.receive(status: 200, receipt: 9)
    state = try restart(state)
    #expect(state.accepted?[first.day]?.revision == 1)
    let replay = try state.prepare(binding: state.binding)
    #expect(replay == request)
    state.receive(status: 200, receipt: 2)
    state = try restart(state)
    try state.enqueue(Photography("LRC1 2026-01-03 0 1 - -"))
    let other = try state.prepare(binding: state.binding)
    let next = try JSONDecoder().decode(Batch.self, from: other)
    #expect(next.aggregates.first?.revision == 1)
    state.receive(status: 200, receipt: 3)
    try state.enqueue(Photography("LRC1 2026-01-02 60 3 1 30"))
    let offsetChange = try state.prepare(binding: state.binding)
    let updated = try JSONDecoder().decode(Batch.self, from: offsetChange)
    #expect(updated.aggregates.first?.revision == 3)
    #expect(updated.aggregates.first?.offsetMinutes == 60)
  }

  @Test func rejectedReplacementAndLaterEditsStayLocalOnManualCursor() throws {
    var state = queue()
    let first = try Photography("LRC1 2026-01-02 0 2 - 10")
    try state.enqueue(first)
    _ = try state.prepare(binding: state.binding)
    state.receive(status: 200, receipt: 1)
    for line in ["LRC1 2026-01-03 0 1 - -", "LRC1 2026-01-02 0 3 - 10"] {
      try state.enqueue(Photography(line))
      _ = try state.prepare(binding: state.binding)
      state.receive(status: 409, receipt: nil)
      state = try restart(state)
      try state.reconcile(
        binding: state.binding, account: 7, client: 2, consentRevision: 3, confirmedCursor: 1)
    }
    state = try restart(state)
    #expect(state.conflicts?[first.day]?.canRetry == false)
    try state.enqueue(Photography("LRC1 2026-01-02 0 4 - 20"))
    state = try restart(state)
    #expect(state.cursor == 1)
    #expect(state.accepted?[first.day]?.revision == 1)
    #expect(state.conflicts?[first.day]?.edits.first?.values["captures"] == 4)
    #expect(state.pending == nil)
  }

  @Test(arguments: [307, 404, 408, 425, 429, 502])
  func transientResponseKeepsExactRequest(status: Int) throws {
    var state = queue()
    try state.enqueue(Photography("LRC1 2026-01-02 0 2 - 10"))
    let original = try state.prepare(binding: state.binding)
    state.receive(status: status, receipt: 1)
    state = try restart(state)
    #expect(!state.paused)
    #expect(state.cursor == 0)
    let retry = try state.prepare(binding: state.binding)
    #expect(retry == original)
    state.receive(status: 200, receipt: 1)
    #expect(state.cursor == 1)
    #expect(state.pending == nil)
  }

  @Test(arguments: [0, 1])
  func reconcileConflictKeepsAllVersionsAndSendsOnlyOtherDay(confirmed: Int) throws {
    var state = queue()
    let first = try Photography("LRC1 2026-01-02 0 2 - 10")
    try state.enqueue(first)
    let original = try state.prepare(binding: state.binding)
    state.receive(status: 409, receipt: 1)
    state = try restart(state)
    #expect(state.cursor == 0)
    #expect(state.paused)
    #expect(state.pending == original)
    try state.reconcile(
      binding: state.binding, account: 7, client: 2, consentRevision: 3, confirmedCursor: confirmed)
    state = try restart(state)
    #expect(state.cursor == 0)
    #expect(state.uploadCursor == confirmed)
    #expect(state.pending == nil)
    try state.enqueue(Photography("LRC1 2026-01-02 0 3 - 10"))
    #expect(throws: PhotographyError.self) { try state.prepare(binding: state.binding) }
    try state.enqueue(Photography("LRC1 2026-01-03 0 1 - -"))
    let next = try state.prepare(binding: state.binding)
    let body = try JSONSerialization.jsonObject(with: next) as! NSDictionary
    #expect(body["cursor"] as? Int == confirmed)
    let totals = try #require(body["aggregates"] as? [NSDictionary])
    #expect(totals.count == 1)
    #expect(totals.first?["day"] as? String == "2026-01-03")
    #expect(totals.first?["revision"] as? Int == 1)
    state.receive(status: 0, receipt: nil)
    try state.enqueue(Photography("LRC1 2026-01-02 0 4 1 10"))
    state = try restart(state)
    let retry = try state.prepare(binding: state.binding)
    #expect(retry == next)
    state.receive(status: 200, receipt: confirmed + 1)
    state.receive(status: 200, receipt: confirmed + 1)
    state = try restart(state)
    #expect(state.cursor == confirmed + 1)
    #expect(state.selectedCursor == nil)
    #expect(state.pending == nil)
    #expect(state.conflicts?[first.day]?.original == original)
    #expect(state.conflicts?[first.day]?.edits.compactMap { $0.values["captures"] } == [3, 4])
    #expect(throws: PhotographyError.self) { try state.prepare(binding: state.binding) }
  }

  @Test(arguments: [1, 2])
  func correctMistypedOrStaleCursorAfterRestart(server: Int) throws {
    var state = queue()
    let binding = state.binding
    let wrong = server == 1 ? 2 : 1
    let original = try Photography("LRC1 2026-01-02 0 2 - 10")
    let other = try Photography("LRC1 2026-01-03 0 4 2 50")
    func review(_ queue: inout PhotographyQueue, _ cursor: Int, retry: String? = nil) throws {
      try queue.reconcile(
        binding: binding, account: 7, client: 2, consentRevision: 3, confirmedCursor: cursor,
        retry: retry)
    }

    try state.enqueue(Photography("LRC1 2026-01-01 0 1 - -"))
    _ = try state.prepare(binding: binding)
    state.receive(status: 200, receipt: 1)
    try state.enqueue(original)
    let first = try state.prepare(binding: binding)
    if server == 2 {
      // The upload committed, then an owner correction invalidated its lost receipt.
      state.receive(status: 0, receipt: nil)
      state = try restart(state)
      let replay = try state.prepare(binding: binding)
      #expect(replay == first)
    }
    state.receive(status: 409, receipt: nil)
    try review(&state, wrong)
    state = try restart(state)
    #expect(state.cursor == 1)
    #expect(state.uploadCursor == wrong)
    #expect(throws: PhotographyError.self) { try review(&state, 3) }
    #expect(throws: PhotographyError.self) { try review(&state, server, retry: original.day) }
    var corrected = state
    try review(&corrected, server)
    #expect(corrected.uploadCursor == server)
    #expect(corrected.cursor == 1)
    try state.enqueue(Photography("LRC1 2026-01-02 0 3 - 10"))
    try state.enqueue(other)
    corrected = try restart(state)
    try review(&corrected, server)
    let unsent = try corrected.prepare(binding: binding)
    let updated = try JSONDecoder().decode(Batch.self, from: unsent)
    #expect(updated.cursor == server)
    #expect(updated.aggregates.map(\.day) == [other.day])

    let second = try state.prepare(binding: binding)
    let rejected = try JSONDecoder().decode(Batch.self, from: second)
    #expect(rejected.cursor == wrong)
    #expect(throws: PhotographyError.self) { try review(&state, server) }
    state.receive(status: 409, receipt: nil)
    state = try restart(state)
    #expect(state.cursor == 1)
    #expect(state.uploadCursor == wrong)
    #expect(throws: PhotographyError.self) { try review(&state, 3) }
    try review(&state, server)
    state = try restart(state)
    #expect(state.conflicts?[other.day]?.original == second)
    #expect(throws: PhotographyError.self) { try state.prepare(binding: binding) }
    #expect(throws: PhotographyError.self) { try review(&state, 0, retry: other.day) }
    #expect(throws: PhotographyError.self) {
      try state.reconcile(
        binding: UUID(), account: 7, client: 2, consentRevision: 3, confirmedCursor: server,
        retry: other.day)
    }
    try review(&state, server, retry: other.day)
    state = try restart(state)
    #expect(throws: PhotographyError.self) { try review(&state, server, retry: other.day) }
    let request = try state.prepare(binding: binding)
    let batch = try JSONDecoder().decode(Batch.self, from: request)
    #expect(batch.cursor == server)
    #expect(batch.aggregates.map(\.day) == [other.day])
    #expect(batch.aggregates.first?.values == other.values)
    #expect(batch.aggregates.first?.revision == 1)
    for code in [401, 403] {
      var denied = state
      denied.receive(status: code, receipt: nil)
      denied = try restart(denied)
      #expect(throws: PhotographyError.self) { try review(&denied, server) }
      #expect(throws: PhotographyError.self) { try review(&denied, server, retry: other.day) }
      #expect(throws: PhotographyError.self) { try denied.prepare(binding: binding) }
    }
    state.receive(status: 0, receipt: nil)
    state = try restart(state)
    #expect(throws: PhotographyError.self) { try review(&state, wrong) }
    let replay = try state.prepare(binding: binding)
    #expect(replay == request)
    state.receive(status: 200, receipt: server + 1)
    state.receive(status: 200, receipt: server + 1)
    state = try restart(state)
    #expect(state.cursor == server + 1)
    #expect(state.selectedCursor == nil)
    #expect(state.pending == nil)
    #expect(state.conflicts?.count == 1)
    #expect(state.conflicts?[original.day]?.original == first)
    #expect(state.conflicts?[original.day]?.edits.first?.values["captures"] == 3)
    #expect(throws: PhotographyError.self) { try review(&state, server + 1, retry: other.day) }
    #expect(throws: PhotographyError.self) { try state.prepare(binding: binding) }
  }

  @Test(arguments: [401, 403, 409])
  func reconciliationRejectsDenialOrMismatchedGrantAndCursor(status: Int) throws {
    var state = queue()
    try state.enqueue(Photography("LRC1 2026-01-01 0 2 - 10"))
    _ = try state.prepare(binding: state.binding)
    state.receive(status: 200, receipt: 1)
    try state.enqueue(Photography("LRC1 2026-01-02 0 2 - 10"))
    let original = try state.prepare(binding: state.binding)
    state.receive(status: status, receipt: nil)
    state = try restart(state)
    let binding = state.binding
    for cursor in (status == 409 ? [0, 3] : [0, 1, 2, 3]) {
      #expect(throws: PhotographyError.self) {
        try state.reconcile(
          binding: binding, account: 7, client: 2, consentRevision: 3, confirmedCursor: cursor)
      }
    }
    for (key, owner, client, revision) in [
      (UUID(), 7, 2, 3), (binding, 9, 2, 3), (binding, 7, 8, 3), (binding, 7, 2, 5),
    ] {
      #expect(throws: PhotographyError.self) {
        try state.reconcile(
          binding: key, account: owner, client: client, consentRevision: revision,
          confirmedCursor: 1)
      }
    }
    state = try restart(state)
    #expect(state.cursor == 1)
    #expect(state.pending == original)
    #expect(state.conflicts == nil)
    #expect(throws: PhotographyError.self) { try state.prepare(binding: binding) }
  }
}
