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

  private let vault: Vault
  private let keychain: CredentialStore
  private let authenticate: (LAContext) async throws -> Bool
  private let send: (URLRequest) async -> (Int, Data)
  private var credentials: Credentials?
  private var context: LAContext?
  private(set) var upload: Task<Void, Never>?
  private var active = true

  init(
    vault: Vault = Vault(
      directory: URL.applicationSupportDirectory.appendingPathComponent("PrivateJournal")),
    keychain: CredentialStore = Keychain(),
    authenticate: @escaping (LAContext) async throws -> Bool = {
      try await $0.evaluatePolicy(
        .deviceOwnerAuthentication, localizedReason: "Open your private journal")
    }, send: @escaping (URLRequest) async -> (Int, Data) = Transport.send
  ) {
    self.vault = vault
    self.keychain = keychain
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
        screen = vault.exists ? .recovery : .pairing
        return
      }
      journal = try vault.load(stored)
      credentials = stored
      screen = .journal
      sync()
    } catch {
      screen = .recovery
    }
  }

  func pair(_ pairing: Pairing, token: String) throws {
    guard active, screen == .pairing, !vault.exists else { throw JournalError.unavailable }
    let stored = try Credentials(pairing: pairing, token: token)
    let empty = Journal(pairing: pairing)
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

  func resignActive() {
    active = false
    // Authentication prompts temporarily deactivate the application.
    if !authenticating { lock() }
  }

  func becomeActive() {
    active = true
    sync()
  }

  func lock() {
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
    // Attempt both steps even if the device locks during deletion.
    let removedKey: Void? = try? keychain.erase()
    do {
      try vault.erase()
      if removedKey == nil { throw JournalError.unavailable }
    } catch {
      warning = "Erasure incomplete. Unlock and retry before changing accounts."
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
          try update { try $0.receive(status: status, body: response, now: Date()) }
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
