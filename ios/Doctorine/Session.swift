import Combine
import Foundation
import LocalAuthentication

@MainActor
final class Session: ObservableObject {
  enum Screen { case locked, pairing, journal, recovery }

  @Published private(set) var screen = Screen.locked
  @Published private(set) var journal: Journal?
  @Published private(set) var authenticating = false
  @Published private(set) var syncing = false
  @Published var warning: String?

  let health: HealthSync?
  private let quickInbox: QuickInbox?
  private let quickChanged: (UUID?) -> Void
  private let vault: Vault
  private let keychain: CredentialStore
  private let authenticate: (LAContext) async throws -> Bool
  private let send: (URLRequest) async -> (Int, Data)
  private var credentials: Credentials?
  private var context: LAContext?
  private(set) var upload: Task<Void, Never>?
  @Published private var active = true

  init(
    vault: Vault = Vault(
      directory: URL.applicationSupportDirectory.appendingPathComponent("PrivateJournal")),
    keychain: CredentialStore = Keychain(),
    health: HealthSync? = nil,
    authenticate: @escaping (LAContext) async throws -> Bool = {
      try await $0.evaluatePolicy(
        .deviceOwnerAuthentication, localizedReason: "Open your private journal")
    }, send: @escaping (URLRequest) async -> (Int, Data) = Transport.send,
    quickInbox: QuickInbox? = nil, quickChanged: @escaping (UUID?) -> Void = { _ in }
  ) {
    self.vault = vault
    self.keychain = keychain
    self.health = health
    self.quickInbox = quickInbox
    self.quickChanged = quickChanged
    self.authenticate = authenticate
    self.send = send
  }

  func unlock() async {
    guard active, screen == .locked, !authenticating else { return }
    warning = nil
    let auth = LAContext()
    context = auth
    authenticating = true
    defer {
      auth.invalidate()
      if context === auth {
        context = nil
        authenticating = false
      }
    }
    do {
      guard try await authenticate(auth), context === auth else { return }
    } catch {
      if context === auth { warning = "Unlock with Face ID, Touch ID or your device passcode." }
      return
    }
    do {
      guard let stored = try keychain.read(using: auth) else {
        screen =
          vault.exists || health?.pairing != nil || health?.storageError == true
          ? .recovery : .pairing
        return
      }
      journal = try vault.load(stored)
      credentials = stored
      screen = .journal
      health?.resume(journal: stored.pairing)
      importQuickRatings()
      sync()
    } catch {
      screen = .recovery
    }
  }

  func pair(_ pairing: Pairing, token: String) throws {
    guard active, screen == .pairing, !vault.exists else { throw JournalError.unavailable }
    let stored = try Credentials(pairing: pairing, token: token)
    let empty = Journal(pairing: pairing)
    try discardQuick()
    try keychain.insert(stored)
    do {
      try vault.persist(empty, using: stored)
    } catch {
      screen = .recovery
      throw error
    }
    credentials = stored
    journal = empty
    warning = nil
    screen = .journal
  }

  func pairHealth(client: Int32, token: String) throws {
    guard active, screen == .journal, let credentials, let health, token != credentials.token
    else { throw JournalError.invalidPairing }
    try health.pair(journal: credentials.pairing, client: client, token: token)
  }

  func resumeBackgroundHealth() {
    guard vault.exists else { return }
    health?.resume(journal: journal?.pairing)
  }

  func resignActive() {
    active = false
    // Authentication prompts temporarily deactivate the application.
    if !authenticating { lockJournal() }
  }

  func becomeActive() {
    active = true
    importQuickRatings()
    sync()
  }

  func lock() {
    health?.lock()
    lockJournal()
  }

  func lockJournal() {
    QuickDraft.shared.cancel()
    context?.invalidate()
    context = nil
    authenticating = false
    upload?.cancel()
    upload = nil
    syncing = false
    credentials = nil
    journal = nil
    warning = nil
    screen = .locked
  }

  func erase() {
    guard active, screen == .journal || screen == .recovery else { return }
    lock()
    // Attempt each store even if the device locks during deletion.
    let removedHealth: Void? = try? eraseHealth()
    let removedQuick: Void? = try? discardQuick()
    let removedKey: Void? = try? keychain.erase()
    do {
      try vault.erase()
      if removedKey == nil || removedHealth == nil || removedQuick == nil {
        throw JournalError.unavailable
      }
    } catch {
      warning = "Erasure incomplete. Unlock and retry before changing accounts."
    }
  }

  private func eraseHealth() throws {
    try health?.erase()
  }

  var quickAccess: QuickAccess? {
    guard active, screen == .journal, journal?.denied == false else { return nil }
    return journal?.quickAccess
  }

  private func discardQuick() throws {
    QuickDraft.shared.cancel()
    guard let quickInbox else { return }
    let reminder = try? quickInbox.reminder()
    try quickInbox.erase()
    quickChanged(reminder?.id)
  }

  func configureQuick(_ access: QuickAccess?) throws {
    guard active, screen == .journal, journal?.denied == false, let quickInbox else {
      throw JournalError.unavailable
    }
    if let access {
      guard quickAccess == nil, access.quietStart != access.quietEnd else {
        throw QuickError.invalid
      }
      try update { $0.quickAccess = access }
      do {
        try quickInbox.enable(access)
      } catch {
        try update { $0.quickAccess = nil }
        throw error
      }
      quickChanged(nil)
    } else {
      try discardQuick()
      try update { $0.quickAccess = nil }
    }
  }

  private func importQuickRatings() {
    guard active, screen == .journal, credentials != nil, let quickInbox else { return }
    do {
      guard let access = quickAccess else {
        if (try? quickInbox.access()) != nil { try discardQuick() }
        return
      }
      guard try quickInbox.access() == access else {
        try configureQuick(nil)
        return
      }
      // The vault can contain a committed ID even after its upload left the queue.
      try quickInbox.drain(
        access: access,
        alreadySaved: { self.journal?.history[$0.uuidString.lowercased()] != nil },
        save: { try self.save(Entry(quick: $0)) })
      quickChanged(nil)
    } catch {
      warning = "Quick capture unavailable. Check storage and unlock again to retry."
    }
  }

  func save(_ entry: Entry) throws {
    try update { try $0.save(entry) }
    sync()
  }

  func resolve(_ action: Journal.Resolution, cursor: Int64) throws {
    try update { try $0.resolve(action, confirmedCursor: cursor) }
    sync()
  }

  private func update(_ change: (inout Journal) throws -> Void) throws {
    guard active, var next = journal, let credentials else { throw JournalError.unavailable }
    try change(&next)
    try vault.persist(next, using: credentials)
    journal = next
    warning = nil
  }

  private func sync() {
    guard active, screen == .journal, upload == nil else { return }
    upload = Task {
      defer {
        if !Task.isCancelled {
          upload = nil
          syncing = false
        }
      }
      do {
        while !Task.isCancelled, let state = journal, !state.denied, !state.paused,
          !state.pending.isEmpty
        {
          let now = Date()
          if let delay = state.retryDelay(now: now) {
            syncing = false
            try await Task.sleep(for: .seconds(delay))
            continue
          }
          syncing = true
          var body: Data?
          try update { body = try $0.prepare(now: now) }
          guard let body, let credentials else { return }
          let (status, response) = await send(Transport.request(for: credentials, body: body))
          // An old request can finish after a lock, erase or fresh pairing.
          try Task.checkCancellation()
          try update {
            try $0.receive(status: status, body: response, now: Date())
            if $0.denied { $0.quickAccess = nil }
          }
          if journal?.denied == true { try discardQuick() }
        }
      } catch {
        if !Task.isCancelled {
          lock()
          warning = "Protected storage unavailable. Unlock to recover the saved queue."
        }
      }
    }
  }
}
