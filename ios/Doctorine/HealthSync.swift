import Combine
import CryptoKit
import Foundation

struct HealthVault {
  let directory: URL

  private struct Saved: Codable {
    let pairing: HealthPairing
    let stream: HealthStream
  }

  private func file(_ metric: HealthMetric) -> URL {
    directory.appendingPathComponent(metric.rawValue)
  }

  func load(_ metric: HealthMetric, using credentials: HealthCredentials) throws -> HealthStream? {
    guard FileManager.default.fileExists(atPath: file(metric).path) else { return nil }
    let box = try AES.GCM.SealedBox(combined: Data(contentsOf: file(metric)))
    let data = try AES.GCM.open(box, using: SymmetricKey(data: credentials.key))
    let saved = try JSONDecoder().decode(Saved.self, from: data)
    guard saved.pairing == credentials.pairing, saved.stream.metric == metric else {
      throw JournalError.invalidPairing
    }
    return saved.stream
  }

  func save(_ stream: HealthStream, using credentials: HealthCredentials) throws {
    var folder = directory
    try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
    var flags = URLResourceValues()
    flags.isExcludedFromBackup = true
    try folder.setResourceValues(flags)
    let data = try JSONEncoder().encode(Saved(pairing: credentials.pairing, stream: stream))
    let box = try AES.GCM.seal(data, using: SymmetricKey(data: credentials.key))
    guard let encrypted = box.combined else { throw JournalError.unavailable }
    var options: Data.WritingOptions = .atomic
    #if os(iOS) && !targetEnvironment(simulator)
      options.insert(.completeFileProtection)
    #endif
    try encrypted.write(to: file(stream.metric), options: options)
  }

  func erase() throws {
    if FileManager.default.fileExists(atPath: directory.path) {
      try FileManager.default.removeItem(at: directory)
    }
  }
}

@MainActor
final class HealthSync: ObservableObject {
  @Published private(set) var streams: [HealthMetric: HealthStream] = [:]
  @Published private(set) var observerErrors: Set<HealthMetric> = []
  @Published private(set) var pairing: HealthPairing?
  @Published private(set) var storageError = false
  @Published private(set) var authorizing: [HealthMetric: UUID] = [:]
  private let keys: HealthCredentialStore
  private let reader: HealthReading
  private let vault: HealthVault
  private let unlocked: () -> Bool
  private let send: (URLRequest) async -> (Int, Data)
  private var credentials: HealthCredentials?
  private(set) var jobs: [HealthMetric: Task<Void, Never>] = [:]
  private var retries: [HealthMetric: Task<Void, Never>] = [:]
  private var backoff: [HealthMetric: Int] = [:]
  private var dirty: Set<HealthMetric> = []

  init(
    reader: HealthReading, vault: HealthVault, keys: HealthCredentialStore,
    unlocked: @escaping () -> Bool,
    send: @escaping (URLRequest) async -> (Int, Data) = Transport.send
  ) {
    self.reader = reader
    self.keys = keys
    self.vault = vault
    self.unlocked = unlocked
    self.send = send
  }

  func pair(journal: Pairing, client: Int32, token: String) throws {
    guard unlocked(), credentials == nil, !storageError else { throw JournalError.unavailable }
    let stored = try HealthCredentials(journal: journal, client: client, token: token)
    try keys.insert(stored)
    credentials = stored
    pairing = stored.pairing
  }

  func resume(journal: Pairing? = nil) {
    guard unlocked() else { return }
    do {
      if let journal, let pairing, journal != pairing.journal { throw JournalError.invalidPairing }
      guard credentials == nil else { return }
      guard let saved = try keys.read() else {
        storageError = FileManager.default.fileExists(atPath: vault.directory.path)
        return
      }
      if let journal, saved.pairing.journal != journal { throw JournalError.invalidPairing }
      try restore(saved)
    } catch {
      lock()
      storageError = true
    }
  }

  private func restore(_ credentials: HealthCredentials) throws {
    var restored: [HealthMetric: HealthStream] = [:]
    for metric in HealthMetric.allCases {
      restored[metric] = try vault.load(metric, using: credentials)
    }
    streams = restored
    storageError = false
    pairing = credentials.pairing
    self.credentials = credentials
    for (metric, stream) in restored where stream.enabled { refresh(metric) }
  }

  func enable(_ metric: HealthMetric, revision: Int32, now: Date = Date()) async throws {
    guard credentials != nil, unlocked(), revision > 0, streams[metric] == nil,
      authorizing[metric] == nil
    else { throw JournalError.invalidPairing }
    let ticket = UUID()
    authorizing[metric] = ticket
    defer { if authorizing[metric] == ticket { authorizing[metric] = nil } }
    try await reader.authorize(metric)
    try Task.checkCancellation()
    guard authorizing[metric] == ticket, unlocked() else { throw CancellationError() }
    var calendar = Calendar(identifier: .gregorian)
    calendar.timeZone = .gmt
    try persist(
      HealthStream(metric: metric, revision: revision, since: calendar.startOfDay(for: now)))
    refresh(metric)
  }

  func disable(_ metric: HealthMetric) throws {
    cancel(metric)
    reader.stop(metric)
    guard let old = streams[metric] else { return }
    guard old.enabled else { return }
    var stopped = HealthStream(
      metric: metric, revision: old.revision, since: old.since, status: .stopped)
    stopped.cursor = old.cursor
    stopped.lastBatchID = old.lastBatchID
    stopped.lastSync = old.lastSync
    streams[metric] = stopped
    try persist(stopped)
  }

  func lock() {
    for metric in HealthMetric.allCases { cancel(metric) }
    streams.removeAll()
    observerErrors.removeAll()
    credentials = nil
    pairing = nil
  }

  func erase() throws {
    let metrics = HealthMetric.allCases.filter {
      FileManager.default.fileExists(
        atPath: vault.directory.appendingPathComponent($0.rawValue).path) || streams[$0] != nil
        || authorizing[$0] != nil
    }
    lock()
    for metric in metrics { reader.stop(metric) }
    let removed: Void? = try? keys.erase()
    let cleared: Void? = try? vault.erase()
    storageError = removed == nil || cleared == nil
    if storageError { throw JournalError.unavailable }
  }

  private func cancel(_ metric: HealthMetric) {
    authorizing[metric] = nil
    jobs.removeValue(forKey: metric)?.cancel()
    retries.removeValue(forKey: metric)?.cancel()
    backoff[metric] = nil
    dirty.remove(metric)
    observerErrors.remove(metric)
  }

  private func persist(_ stream: HealthStream) throws {
    try Task.checkCancellation()
    guard unlocked(), let credentials else { throw JournalError.unavailable }
    try vault.save(stream, using: credentials)
    streams[stream.metric] = stream
  }

  @discardableResult
  func refresh(_ metric: HealthMetric) -> Task<Void, Never>? {
    guard unlocked(), streams[metric]?.enabled == true, credentials != nil else { return nil }
    if let job = jobs[metric] {
      dirty.insert(metric)
      return job
    }
    retries.removeValue(forKey: metric)?.cancel()
    let job = Task {
      defer { if !Task.isCancelled { jobs[metric] = nil } }
      await installObserver(metric)
      repeat {
        dirty.remove(metric)
        await sync(metric)
      } while !Task.isCancelled && dirty.contains(metric)
    }
    jobs[metric] = job
    return job
  }

  private func installObserver(_ metric: HealthMetric) async {
    guard !Task.isCancelled else { return }
    do {
      try await reader.observe(metric) { [weak self] success in
        guard let self, self.streams[metric]?.enabled == true else { return }
        guard success else {
          self.observerErrors.insert(metric)
          return
        }
        await self.refresh(metric)?.value
      }
      if !Task.isCancelled { observerErrors.remove(metric) }
    } catch {
      if !Task.isCancelled { observerErrors.insert(metric) }
    }
  }

  private func sync(_ metric: HealthMetric) async {
    guard !Task.isCancelled, unlocked(), let credentials, var stream = streams[metric],
      stream.enabled
    else { return }
    do {
      let readAt = Date()
      let delta = try await reader.changes(for: stream)
      try Task.checkCancellation()
      guard delta.readable else {
        stream.status = .noReadableData
        try persist(stream)
        return
      }
      let previous = stream.anchor
      let deferred = stream.ingest(delta, readAt: readAt)
      let settledAnchor = stream.anchor
      // Preserve an uncertain delivery until the server confirms its cursor.
      if stream.pending == nil { stream.prepare(credentials.pairing) }
      // Re-read uncertain changes from the last settled anchor. This also
      // preserves evidence for a deleted final sample after an offline retry.
      if stream.pending != nil { stream.anchor = previous }
      if deferred && stream.pending == nil { stream.status = .waiting }
      try persist(stream)
      guard stream.pending != nil else {
        if deferred { retry(metric) }
        return
      }
      let last = try await request(stream.probe(credentials.pairing), credentials)
      if last.cursor == stream.cursor {
        guard last.batchID == stream.lastBatchID else { throw JournalError.conflict }
      } else {
        try stream.acknowledge(last)
      }
      stream.prepare(credentials.pairing)
      if stream.pending == nil { stream.anchor = settledAnchor }
      try persist(stream)
      while let pending = stream.pending {
        let receipt = try await request(pending, credentials)
        try stream.acknowledge(receipt)
        stream.prepare(credentials.pairing)
        if stream.pending == nil { stream.anchor = settledAnchor }
        if deferred && stream.pending == nil { stream.status = .waiting }
        try persist(stream)
      }
      backoff[metric] = nil
      if deferred { retry(metric) }
    } catch {
      guard !Task.isCancelled, unlocked(), var saved = streams[metric] else { return }
      switch error {
      case SyncError.denied: saved.status = .denied
      case SyncError.rejected:
        // A rejected write has no receipt. Rebuild from the last settled
        // anchor after a correction or manual retry, never after a lost reply.
        saved.pending = nil
        saved.status = .rejected
      case JournalError.conflict: saved.status = .conflict
      default: saved.status = saved.pending == nil ? .unavailable : .queued
      }
      if !saved.enabled { reader.stop(metric) }
      do {
        try persist(saved)
        if saved.enabled && saved.status != .rejected { retry(metric) }
      } catch {
        lock()
      }
    }
  }

  private func retry(_ metric: HealthMetric) {
    let delay = min(300, (backoff[metric] ?? 1) * 2)
    backoff[metric] = delay
    retries[metric]?.cancel()
    retries[metric] = Task { [weak self] in
      do { try await Task.sleep(for: .seconds(delay)) } catch { return }
      self?.refresh(metric)
    }
  }

  private enum SyncError: Error { case denied, rejected }

  private func request(_ batch: HealthBatch, _ credentials: HealthCredentials) async throws
    -> HealthReceipt
  {
    try Task.checkCancellation()
    guard unlocked() else { throw JournalError.unavailable }
    let url = credentials.pairing.origin.appendingPathComponent("api/sync/healthkit/v1")
    let request = Transport.request(url: url, token: credentials.token, body: try batch.encoded())
    let (status, data) = await send(request)
    try Task.checkCancellation()
    guard unlocked() else { throw JournalError.unavailable }
    switch status {
    case 200: return try JSONDecoder().decode(HealthReceipt.self, from: data)
    case 401, 403: throw SyncError.denied
    case 400 where batch.changes != nil: throw SyncError.rejected
    case 409: throw JournalError.conflict
    default: throw JournalError.unavailable
    }
  }
}
