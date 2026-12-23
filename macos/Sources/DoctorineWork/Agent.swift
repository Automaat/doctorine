import AppKit
import DoctorineSync
import SwiftUI

@MainActor
final class Agent: NSObject, ObservableObject {
  @Published var selected: Set<Category> = []
  @Published private(set) var queue: Queue?
  @Published private(set) var running = false
  @Published private(set) var status = "Collection and uploads are off."

  private let storage: Storage?
  private let keychain: any PairingStore

  init(storage: Storage? = try? Storage(), keychain: any PairingStore = Keychain()) {
    self.storage = storage
    self.keychain = keychain
  }

  private var sampler = Sampler()
  private var loop: Task<Void, Never>?
  private var upload: Task<Void, Never>?
  private var nextSync = Date.distantPast
  private var centers: [NotificationCenter] = []

  func pair(account: String, client: String, revision: String, origin: String, token: String) {
    guard let storage, !storage.exists, queue == nil else {
      status = "Use the existing pairing or close other copies before pairing."
      return
    }
    do {
      let grant = try Grant(
        account: Int(account) ?? 0, client: Int(client) ?? 0,
        workRevision: Int(revision) ?? 0, origin: origin)
      let pairing = try Pairing(grant: grant, token: token)
      let fresh = Queue(grant: grant)
      try keychain.add(pairing)
      do {
        try storage.save(fresh, using: pairing)
      } catch {
        try keychain.remove()
        throw error
      }
      queue = fresh
      status = "Paired locally. Choose categories before starting."
    } catch ClientError.invalidPairing {
      status = "Check the HTTPS origin, account, client, consent revision and device key."
    } catch { storageFailure() }
  }

  func restore() {
    do {
      guard let storage else { throw ClientError.unavailable }
      queue = try storage.load(using: keychain.read())
      status = "Restored. Review this account and select categories before starting."
    } catch { storageFailure() }
  }

  func wipe() {
    pause()
    guard let storage else {
      storageFailure()
      return
    }
    do {
      try keychain.remove()
      try storage.remove()
      queue = nil
      selected = []
      nextSync = .distantPast
      status = "Local pairing and queue removed. Revoke the client in Doctorine."
    } catch { storageFailure() }
  }

  func resolve(cursor: String, retry day: String? = nil) {
    guard var state = queue, let confirmed = Int(cursor), !running else { return }
    do {
      let message: String
      if state.canReviewHeldDays {
        try state.reviewHeldDays(confirmedCursor: confirmed, retry: day)
        message =
          day.map { "Queued \($0) for retry when you start sync." }
          ?? "Updated the next upload cursor. Set-aside days remain on this Mac."
      } else {
        guard day == nil else { return }
        try state.resolve(confirmedCursor: confirmed)
        message =
          state.pending == nil
          ? "Day set aside. Other days can now sync."
          : "Ready to retry the saved request when you start sync."
      }
      try persist(state, using: keychain.read())
      status = message
    } catch { status = "Check the cursor and Keychain. Nothing was resumed." }
  }

  func start(workspace: NotificationCenter? = nil, distributed: NotificationCenter? = nil) {
    guard let queue, !selected.isEmpty, !running, queue.stop == nil else { return }
    guard (try? keychain.read().grant) == queue.grant else {
      storageFailure()
      return
    }
    running = true
    status = "Collecting selected categories. Uploads enabled."
    let center = workspace ?? NSWorkspace.shared.notificationCenter
    let locks = distributed ?? DistributedNotificationCenter.default()
    centers = [center, locks]
    for name in [
      NSWorkspace.willSleepNotification, NSWorkspace.screensDidSleepNotification,
      NSWorkspace.sessionDidResignActiveNotification,
    ] {
      center.addObserver(self, selector: #selector(suspend), name: name, object: nil)
    }
    locks.addObserver(
      self, selector: #selector(suspend), name: .init("com.apple.screenIsLocked"), object: nil)
    loop = Task {
      while !Task.isCancelled {
        tick()
        try? await Task.sleep(for: .seconds(5))
      }
    }
  }

  @objc private func suspend(_ notification: Notification) {
    pause()
    status = "Paused for screen lock, sleep or user switch. Resume when ready."
  }

  func pause() {
    for center in centers { center.removeObserver(self) }
    centers = []
    running = false
    loop?.cancel()
    loop = nil
    upload?.cancel()
    upload = nil
    sampler.interrupt()
    status = "Paused. Queued totals stay on this Mac."
  }

  private func storageFailure() {
    pause()
    status = "Cannot access this pairing or queue. Check Keychain and close other copies."
  }

  private func persist(_ state: Queue, using pairing: Pairing) throws {
    guard let storage else { throw ClientError.unavailable }
    try storage.save(state, using: pairing)
    queue = state
  }

  private func tick() {
    guard running, var state = queue else { return }
    do {
      let pairing = try keychain.read()
      guard state.grant == pairing.grant else { throw ClientError.mismatch }
      let now = Date()
      let idle = CGEventSource.secondsSinceLastEventType(
        .combinedSessionState,
        eventType: CGEventType(rawValue: UInt32.max)!)
      guard let app = NSWorkspace.shared.frontmostApplication,
        let sample = Sample.foreground(
          at: now, process: app.processIdentifier,
          bundle: app.bundleIdentifier, idle: idle,
          selected: selected)
      else {
        pause()
        status = "Foreground or idle signal unavailable. Check access before resuming."
        return
      }
      var calendar = Calendar(identifier: .gregorian)
      calendar.timeZone = .current
      sampler.observe(sample, selected: selected, calendar: calendar, days: &state.days)
      let body =
        upload == nil && (now >= nextSync || nextSync.timeIntervalSince(now) > 300)
        ? try state.prepare(for: pairing.grant, now: now) : nil
      if state.days != queue?.days || body != nil { try persist(state, using: pairing) }
      if let body {
        upload = Task {
          guard !Task.isCancelled else { return }
          let result = await Upload.sendWithDetails(
            body, origin: pairing.grant.origin, token: pairing.token)
          guard !Task.isCancelled else { return }
          finish(
            body, status: result.status, receipt: result.receipt,
            requiresHTTPS: result.requiresHTTPS)
        }
      }
    } catch { storageFailure() }
  }

  private func finish(_ body: Data, status code: Int, receipt: Int?, requiresHTTPS: Bool) {
    upload = nil
    guard running, var state = queue else { return }
    do {
      let now = Date()
      try state.receive(
        body, status: code, receipt: receipt, requiresHTTPS: requiresHTTPS, now: now)
      try persist(state, using: keychain.read())
      if let stop = state.stop {
        pause()
        status = stop.rawValue
      } else if state.pending != nil {
        status = "Offline or receipt unavailable. Will retry the same request."
      } else {
        let latest = state.days.keys.max()
        let backlog = state.days.values.contains {
          $0.dirty && $0.day != latest && !state.conflicts.contains($0.day)
        }
        nextSync = backlog ? now : now.addingTimeInterval(300)
        status = "Collecting. Last receipt at " + now.formatted(date: .omitted, time: .standard)
      }
    } catch { storageFailure() }
  }
}
