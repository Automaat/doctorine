import DoctorineSync
import Foundation

enum PhotographyError: Error {
  case invalidPreview, unavailable, busy
}

struct Photography: Codable {
  let day: String
  let offset: Int
  let values: [String: Int]

  init(_ line: String) throws {
    let fields = line.split(separator: " ").map(String.init)
    guard fields.count == 6, fields[0] == "LRC1",
      fields[1].wholeMatch(of: /[0-9]{4}-[0-9]{2}-[0-9]{2}/) != nil,
      let offset = Int(fields[2]), (-840...840).contains(offset)
    else { throw PhotographyError.invalidPreview }
    let date = DateFormatter()
    date.calendar = Calendar(identifier: .gregorian)
    date.locale = Locale(identifier: "en_US_POSIX")
    date.timeZone = TimeZone(secondsFromGMT: 0)
    date.dateFormat = "yyyy-MM-dd"
    guard let parsed = date.date(from: fields[1]), date.string(from: parsed) == fields[1] else {
      throw PhotographyError.invalidPreview
    }
    var values: [String: Int] = [:]
    for (key, field) in zip(["captures", "edits", "inferred_seconds"], fields.dropFirst(3)) {
      if field == "-" { continue }
      let limit = key == "inferred_seconds" ? 90000 : 100000
      guard let count = Int(field), (1...limit).contains(count) else {
        throw PhotographyError.invalidPreview
      }
      values[key] = count
    }
    guard values["captures"] != nil || values["edits"] != nil,
      (values["inferred_seconds"] ?? 0) <= (values["captures"] ?? 0) * 900
    else {
      throw PhotographyError.invalidPreview
    }
    day = fields[1]
    self.offset = offset
    self.values = values
  }

  func aggregate(revision: Int) -> Batch.Aggregate {
    Batch.Aggregate(
      family: "photography", day: day, offsetMinutes: offset,
      revision: revision, coverage: "partial", values: values)
  }
}

struct PhotographyQueue: Codable {
  struct Conflict: Codable {
    let original: Data
    let usedManualCursor: Bool?
    var edits: [Photography] = []

    var canRetry: Bool { usedManualCursor == true && edits.isEmpty }
  }

  let origin: URL
  let account: Int
  let client: Int
  let consentRevision: Int
  let binding: UUID
  // Only a receipt changes the range of cursor choices.
  private(set) var cursor = 0
  private(set) var selectedCursor: Int?
  var uploadCursor: Int { selectedCursor ?? cursor }
  private(set) var pending: Data?
  private(set) var paused = false
  private(set) var attempted = false
  // An older paused queue has no status. Never infer that it was a 409.
  private(set) var pauseStatus: Int?
  private(set) var conflicts: [String: Conflict]?
  // Older queues have no receipt history. Never guess a revision from a held request.
  private(set) var accepted: [String: Batch.Aggregate]?

  var canCorrectCursor: Bool { selectedCursor != nil && !paused && !attempted }

  mutating func enqueue(_ preview: Photography) throws {
    guard !paused else { throw PhotographyError.busy }
    if conflicts?[preview.day] != nil {
      conflicts?[preview.day]?.edits.append(preview)
      return
    }
    guard pending == nil else { throw PhotographyError.busy }
    let previous = accepted?[preview.day]
    if previous?.values == preview.values && previous?.offsetMinutes == preview.offset { return }
    let row = preview.aggregate(revision: (previous?.revision ?? 0) + 1)
    pending = try JSONEncoder().encode(
      Batch(accountID: account, cursor: uploadCursor, aggregates: [row]))
  }

  mutating func prepare(binding: UUID) throws -> Data {
    guard binding == self.binding, !paused, let pending else { throw PhotographyError.unavailable }
    attempted = true
    return pending
  }

  mutating func receive(status: Int, receipt: Int?) {
    guard !paused, attempted, let pending else { return }
    if status == 200, receipt == uploadCursor + 1 {
      guard let batch = try? checkedBatch(pending), batch.cursor == uploadCursor else { return }
      let row = batch.aggregates[0]
      if accepted == nil { accepted = [:] }
      accepted?[row.day] = row
      cursor = uploadCursor + 1
      selectedCursor = nil
      self.pending = nil
      attempted = false
    } else if (400...499).contains(status), ![404, 408, 425, 429].contains(status) {
      paused = true
      pauseStatus = status
    }
  }

  private func checkedBatch(_ data: Data) throws -> Batch {
    let batch = try JSONDecoder().decode(Batch.self, from: data)
    guard batch.accountID == account, batch.aggregates.count == 1,
      let total = batch.aggregates.first, total.family == "photography",
      total.revision == (accepted?[total.day]?.revision ?? 0) + 1
    else { throw PhotographyError.unavailable }
    return batch
  }

  mutating func reconcile(
    binding: UUID, account: Int, client: Int, consentRevision: Int, confirmedCursor: Int,
    retry day: String? = nil
  ) throws {
    guard binding == self.binding, account == self.account, client == self.client,
      consentRevision == self.consentRevision,
      confirmedCursor == cursor || confirmedCursor == cursor + 1
    else { throw PhotographyError.unavailable }

    if paused {
      guard pauseStatus == 409, attempted, let pending, day == nil else {
        throw PhotographyError.unavailable
      }
      let batch = try checkedBatch(pending)
      let rejected = batch.aggregates[0].day
      guard batch.cursor == uploadCursor, conflicts?[rejected] == nil else {
        throw PhotographyError.unavailable
      }
      if conflicts == nil { conflicts = [:] }
      // Only a previously unsaved day can be retried after correcting a cursor.
      conflicts?[rejected] = Conflict(
        original: pending, usedManualCursor: selectedCursor != nil && accepted?[rejected] == nil)
      self.pending = nil
      attempted = false
      paused = false
      pauseStatus = nil
    } else if let day {
      // Only a separately confirmed, unchanged day rejected on a manual cursor can leave the hold.
      guard pending == nil, !attempted, let held = conflicts?[day], held.canRetry else {
        throw PhotographyError.unavailable
      }
      let batch = try checkedBatch(held.original)
      guard batch.aggregates[0].day == day else { throw PhotographyError.unavailable }
      pending = try JSONEncoder().encode(
        Batch(accountID: account, cursor: confirmedCursor, aggregates: batch.aggregates))
      conflicts?.removeValue(forKey: day)
    } else {
      guard canCorrectCursor else { throw PhotographyError.unavailable }
      if let pending {
        let batch = try checkedBatch(pending)
        guard batch.cursor == uploadCursor else { throw PhotographyError.unavailable }
        self.pending = try JSONEncoder().encode(
          Batch(accountID: account, cursor: confirmedCursor, aggregates: batch.aggregates))
      }
    }
    selectedCursor = confirmedCursor
  }
}
