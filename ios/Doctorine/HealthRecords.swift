import CryptoKit
import Foundation

enum HealthMetric: String, CaseIterable, Codable {
  case steps, sleep, weight
  case restingHeart = "resting_heart_rate"
  case pressure = "blood_pressure"

  var daily: Bool { self != .weight && self != .pressure }

  var unit: String {
    switch self {
    case .steps: return "count"
    case .sleep: return "min"
    case .weight: return "kg"
    case .restingHeart: return "bpm"
    case .pressure: return "mmHg"
    }
  }
}

enum HealthCoverage: String, Codable {
  case partial, unknown, complete
}

struct HealthPoint: Codable, Equatable {
  let id: String
  let at: Date
  let value: Double
  var end: Date?
  var diastolic: Double?

  static func key(_ uuid: UUID) -> String {
    SHA256.hash(data: Data(uuid.uuidString.utf8)).map { String(format: "%02x", $0) }.joined()
  }

  static func day(_ date: Date) -> String {
    String(date.ISO8601Format().prefix(10))
  }
}

struct HealthDelta {
  let anchor: Data
  var added: [HealthPoint] = []
  var removed: Set<String> = []
  var replaceSteps = false
  var readable = true
  // Only an explicit source assertion can certify a whole UTC bucket.
  var coverage: [String: HealthCoverage] = [:]
}

struct HealthChange: Codable, Equatable {
  let id: String
  var at: Date?
  var end: Date?
  var value: Double?
  var unit: String?
  var diastolic: Double?
  var deleted: Bool?
  var coverage: HealthCoverage?
  var firstDay: String?

  enum CodingKeys: String, CodingKey {
    case id, at, end, value, unit, diastolic, deleted, coverage
    case firstDay = "first_day"
  }

  init(id: String, point: HealthPoint?, metric: HealthMetric) {
    self.id = id
    guard let point else {
      deleted = true
      return
    }
    at = point.at
    end = point.end
    value = point.value
    unit = metric.unit
    diastolic = point.diastolic
    if metric.daily { coverage = .unknown }
  }
}

enum HealthProjection {
  static func readings(_ metric: HealthMetric, _ points: [String: HealthPoint]) -> [String:
    HealthChange]
  {
    var values: [String: HealthPoint] = [:]
    switch metric {
    case .weight, .pressure:
      values = points
    case .steps, .restingHeart:
      for p in points.values {
        let day = HealthPoint.day(p.at)
        if let old = values[day], (old.at, old.id) >= (p.at, p.id) { continue }
        values[day] = p
      }
    case .sleep:
      values = sleep(points.values.sorted { $0.at < $1.at })
    }
    return Dictionary(
      uniqueKeysWithValues: values.map {
        ($0.key, HealthChange(id: $0.key, point: $0.value, metric: metric))
      })
  }

  // Union simultaneous sleep stages across sources before totaling by wake day.
  private static func sleep(_ sorted: [HealthPoint]) -> [String: HealthPoint] {
    var merged: [DateInterval] = []
    for p in sorted {
      guard let end = p.end, end > p.at else { continue }
      if let last = merged.last, p.at <= last.end {
        merged[merged.count - 1] = DateInterval(start: last.start, end: max(last.end, end))
      } else {
        merged.append(DateInterval(start: p.at, end: end))
      }
    }
    var nights: [String: HealthPoint] = [:]
    for interval in merged {
      let day = HealthPoint.day(interval.end)
      let previous = nights[day]
      nights[day] = HealthPoint(
        id: day, at: previous?.at ?? interval.start,
        value: (previous?.value ?? 0) + interval.duration / 60, end: interval.end)
    }
    return nights
  }
}

struct HealthBatch: Codable {
  let accountID: Int32
  let clientID: Int32
  let consentRevision: Int32
  let metric: HealthMetric
  var cursor: Int64?
  var batchID: String?
  var changes: [HealthChange]?

  enum CodingKeys: String, CodingKey {
    case accountID = "account_id"
    case clientID = "client_id"
    case consentRevision = "consent_revision"
    case batchID = "batch_id"
    case metric, cursor, changes
  }

  func encoded() throws -> Data {
    let encoder = JSONEncoder()
    encoder.outputFormatting = .sortedKeys
    encoder.dateEncodingStrategy = .custom { date, encoder in
      var container = encoder.singleValueContainer()
      try container.encode(
        date.ISO8601Format(.iso8601(timeZone: .gmt, includingFractionalSeconds: true)))
    }
    return try encoder.encode(self)
  }
}

struct HealthReceipt: Codable {
  let cursor: Int64
  let batchID: String?

  enum CodingKeys: String, CodingKey {
    case cursor
    case batchID = "batch_id"
  }
}

struct HealthStream: Codable {
  enum Status: String, Codable {
    case waiting, noReadableData, current, queued, unavailable, denied, conflict, stopped
  }

  let metric: HealthMetric
  let revision: Int32
  let since: Date
  var anchor: Data?
  var points: [String: HealthPoint] = [:]
  var dayCoverage: [String: HealthCoverage]?
  var acknowledged: [String: HealthChange] = [:]
  var pending: HealthBatch?
  var cursor: Int64 = 0
  var lastBatchID: String?
  var lastSync: Date?
  var status = Status.waiting

  var enabled: Bool { ![.denied, .conflict, .stopped].contains(status) }

  mutating func ingest(_ delta: HealthDelta, readAt: Date = Date()) {
    guard delta.readable else { return }
    let before = metric.daily ? HealthProjection.readings(metric, points) : [:]
    if delta.replaceSteps && metric == .steps { points.removeAll() }
    for p in delta.added { points[p.id] = p }
    for id in delta.removed { points[id] = nil }
    anchor = delta.anchor
    guard metric.daily else { return }
    let first = HealthPoint.day(since)
    let today = HealthPoint.day(readAt)
    var coverage: [String: HealthCoverage] = [:]
    for (day, reading) in HealthProjection.readings(metric, points) {
      if day <= first || day >= today {
        coverage[day] = .partial
      } else if let evidence = delta.coverage[day] {
        coverage[day] = evidence
      } else if before[day] == reading || dayCoverage?[day] == .partial {
        coverage[day] = dayCoverage?[day] ?? .unknown
      } else {
        coverage[day] = .unknown
      }
    }
    dayCoverage = coverage
  }

  func probe(_ pairing: HealthPairing) -> HealthBatch {
    HealthBatch(
      accountID: pairing.account, clientID: pairing.client,
      consentRevision: revision, metric: metric)
  }

  mutating func prepare(_ pairing: HealthPairing) {
    guard pending == nil, enabled else { return }
    var values = HealthProjection.readings(metric, points)
    if metric.daily {
      for day in values.keys {
        let coverage = dayCoverage?[day] ?? .unknown
        values[day]?.coverage = coverage
        if coverage == .complete { values[day]?.firstDay = HealthPoint.day(since) }
      }
    }
    let keys = Set(values.keys).union(acknowledged.keys)
    let changes = keys.filter { values[$0] != acknowledged[$0] }.sorted().prefix(100).map {
      values[$0] ?? HealthChange(id: $0, point: nil, metric: metric)
    }
    guard !changes.isEmpty else {
      pending = nil
      status = values.isEmpty ? .noReadableData : .current
      return
    }
    status = .queued
    var batch = probe(pairing)
    batch.changes = changes
    batch.cursor = cursor
    batch.batchID = UUID().uuidString.lowercased()
    pending = batch
  }

  mutating func acknowledge(_ receipt: HealthReceipt) throws {
    guard enabled, let pending, pending.cursor == cursor, cursor < Int64.max,
      receipt.cursor == cursor + 1, let id = pending.batchID, receipt.batchID == id,
      let changes = pending.changes
    else { throw JournalError.conflict }
    for change in changes { acknowledged[change.id] = change.deleted == true ? nil : change }
    cursor = receipt.cursor
    lastBatchID = receipt.batchID
    lastSync = Date()
    self.pending = nil
  }
}
