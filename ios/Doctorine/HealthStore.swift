import Foundation
import HealthKit

@MainActor
protocol HealthReading {
  func authorize(_ metric: HealthMetric) async throws
  func changes(for stream: HealthStream) async throws -> HealthDelta
  func observe(_ metric: HealthMetric, update: @escaping @MainActor (Bool) async -> Void)
    async throws
  func stop(_ metric: HealthMetric)
}

extension HealthMetric {
  fileprivate var type: HKSampleType {
    switch self {
    case .steps: return HKQuantityType(.stepCount)
    case .sleep: return HKCategoryType(.sleepAnalysis)
    case .weight: return HKQuantityType(.bodyMass)
    case .restingHeart: return HKQuantityType(.restingHeartRate)
    case .pressure: return HKCorrelationType(.bloodPressure)
    }
  }

  fileprivate var permissions: Set<HKObjectType> {
    if self == .pressure {
      return [HKQuantityType(.bloodPressureSystolic), HKQuantityType(.bloodPressureDiastolic)]
    }
    return [type]
  }
}

@MainActor
final class HealthRegistrations {
  private var pending: [HealthMetric: Task<Void, Error>] = [:]

  // A lock cancels the caller. A subsequent unlock must still see the
  // outcome of the system registration that is already in progress.
  func start(_ metric: HealthMetric, _ register: @escaping @MainActor () async throws -> Void)
    -> Task<Void, Error>
  {
    if let current = pending[metric] { return current }
    let task = Task {
      defer { if !Task.isCancelled { pending[metric] = nil } }
      try Task.checkCancellation()
      try await register()
    }
    pending[metric] = task
    return task
  }

  func stop(_ metric: HealthMetric) {
    pending.removeValue(forKey: metric)?.cancel()
  }
}

@MainActor
final class AppleHealthReader: HealthReading {
  private lazy var store = HKHealthStore()
  private var queries: [HealthMetric: HKObserverQuery] = [:]
  private let registrations = HealthRegistrations()

  func authorize(_ metric: HealthMetric) async throws {
    guard HKHealthStore.isHealthDataAvailable() else { throw JournalError.unavailable }
    try await store.requestAuthorization(toShare: [], read: metric.permissions)
  }

  func observe(_ metric: HealthMetric, update: @escaping @MainActor (Bool) async -> Void)
    async throws
  {
    try await registrations.start(metric) { [self] in
      try await register(metric, update: update)
    }.value
  }

  private func register(_ metric: HealthMetric, update: @escaping @MainActor (Bool) async -> Void)
    async throws
  {
    guard queries[metric] == nil else { return }
    let query = HKObserverQuery(sampleType: metric.type, predicate: nil) { _, complete, error in
      Task { @MainActor in await Self.deliver(error == nil, update: update, complete: complete) }
    }
    queries[metric] = query
    store.execute(query)
    do {
      try await store.enableBackgroundDelivery(for: metric.type, frequency: .hourly)
    } catch {
      if queries[metric] === query { stop(metric) }
      throw error
    }
  }

  static func deliver(
    _ success: Bool, update: @MainActor (Bool) async -> Void, complete: () -> Void
  ) async {
    defer { complete() }
    await update(success)
  }

  func stop(_ metric: HealthMetric) {
    registrations.stop(metric)
    if let query = queries.removeValue(forKey: metric) { store.stop(query) }
    store.disableBackgroundDelivery(for: metric.type) { _, _ in }
  }

  func changes(for stream: HealthStream) async throws -> HealthDelta {
    guard HKHealthStore.isHealthDataAvailable() else { throw JournalError.unavailable }
    let filter = HKQuery.predicateForSamples(
      withStart: stream.since, end: nil, options: .strictStartDate)
    let predicate = HKSamplePredicate.sample(type: stream.metric.type, predicate: filter)
    var anchor: HKQueryAnchor?
    if let data = stream.anchor {
      guard
        let saved = try NSKeyedUnarchiver.unarchivedObject(ofClass: HKQueryAnchor.self, from: data)
      else { throw JournalError.unavailable }
      anchor = saved
    }
    var added: [HealthPoint] = []
    var removed: Set<String> = []
    var changed = false
    var deletion = false
    while true {
      try Task.checkCancellation()
      let page = try await HKAnchoredObjectQueryDescriptor(
        predicates: [predicate], anchor: anchor, limit: 500
      ).result(for: store)
      anchor = page.newAnchor
      if page.addedSamples.isEmpty && page.deletedObjects.isEmpty { break }
      changed = true
      deletion = deletion || !page.deletedObjects.isEmpty
      if stream.metric != .steps {
        for sample in page.addedSamples {
          if let point = try Self.convert(sample, metric: stream.metric) { added.append(point) }
        }
        for item in page.deletedObjects { removed.insert(HealthPoint.key(item.uuid)) }
      }
    }
    guard let anchor else { throw JournalError.unavailable }
    let data = try NSKeyedArchiver.archivedData(withRootObject: anchor, requiringSecureCoding: true)
    var delta = HealthDelta(anchor: data, added: added, removed: removed)
    if stream.metric == .steps && changed {
      delta.added = try await steps(since: stream.since, filter: filter)
      guard !delta.added.isEmpty || deletion else {
        return HealthDelta(anchor: data, readable: false)
      }
      delta.replaceSteps = true
    }
    // Read denial and an empty store look alike. A saved queue alone is
    // never evidence that this installation can still read the type.
    if delta.added.isEmpty {
      let visible = try await HKSampleQueryDescriptor(
        predicates: [predicate], sortDescriptors: [], limit: 1
      ).result(for: store)
      delta.readable = !visible.isEmpty || !removed.isEmpty || delta.replaceSteps
    }
    return delta
  }

  private func steps(since: Date, filter: NSPredicate) async throws -> [HealthPoint] {
    // Let HealthKit reconcile overlapping phone and watch step streams.
    let query = HKStatisticsCollectionQueryDescriptor(
      predicate: .quantitySample(type: HKQuantityType(.stepCount), predicate: filter),
      options: .cumulativeSum, anchorDate: since, intervalComponents: DateComponents(second: 86400))
    let totals = try await query.result(for: store)
    var points: [HealthPoint] = []
    totals.enumerateStatistics(from: since, to: Date()) { interval, _ in
      guard let count = interval.sumQuantity()?.doubleValue(for: .count()) else { return }
      points.append(
        HealthPoint(
          id: HealthPoint.day(interval.startDate), at: interval.startDate,
          value: count.rounded()))
    }
    return points
  }

  nonisolated static func convert(_ sample: HKSample, metric: HealthMetric) throws -> HealthPoint? {
    let id = HealthPoint.key(sample.uuid)
    let at = sample.startDate
    guard sample.sampleType == metric.type else { throw JournalError.invalidEntry }
    switch metric {
    case .steps: throw JournalError.invalidEntry
    case .weight, .restingHeart:
      guard let quantity = sample as? HKQuantitySample else { throw JournalError.invalidEntry }
      let unit: HKUnit =
        metric == .weight ? .gramUnit(with: .kilo) : .count().unitDivided(by: .minute())
      return HealthPoint(id: id, at: at, value: quantity.quantity.doubleValue(for: unit))
    case .sleep:
      guard let category = sample as? HKCategorySample,
        let stage = HKCategoryValueSleepAnalysis(rawValue: category.value),
        HKCategoryValueSleepAnalysis.allAsleepValues.contains(stage)
      else { return nil }
      return HealthPoint(
        id: id, at: at, value: sample.endDate.timeIntervalSince(at) / 60,
        end: sample.endDate)
    case .pressure:
      guard let pair = sample as? HKCorrelation else { throw JournalError.invalidEntry }
      func component(_ type: HKQuantityTypeIdentifier) -> Double? {
        let objects = pair.objects(for: HKQuantityType(type))
        guard objects.count == 1, let value = objects.first as? HKQuantitySample else {
          return nil
        }
        return value.quantity.doubleValue(for: .millimeterOfMercury())
      }
      guard let high = component(.bloodPressureSystolic),
        let low = component(.bloodPressureDiastolic)
      else { return nil }
      let point = HealthPoint(id: id, at: at, value: high, diastolic: low)
      return point.valid(for: metric) ? point : nil
    }
  }
}
