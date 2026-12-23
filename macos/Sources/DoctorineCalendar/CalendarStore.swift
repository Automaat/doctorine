import CryptoKit
import Darwin
import DoctorineSync
import Foundation
import Security

struct CalendarCipher {
  private let key: SymmetricKey

  init(token: String) {
    key = HKDF<SHA256>.deriveKey(
      inputKeyMaterial: SymmetricKey(data: Data(token.utf8)),
      info: Data("DoctorineCalendar.v1".utf8), outputByteCount: 32)
  }

  func seal(_ outbox: Outbox) throws -> Data {
    guard let data = try AES.GCM.seal(JSONEncoder().encode(outbox), using: key).combined else {
      throw CalendarFailure.unavailable
    }
    return data
  }

  func open(_ data: Data) throws -> Outbox {
    let bytes = try AES.GCM.open(AES.GCM.SealedBox(combined: data), using: key)
    return try JSONDecoder().decode(Outbox.self, from: bytes)
  }
}

struct CalendarPairing: Codable {
  let token: String
  private let origin: URL
  private let account: Int
  private let client: Int
  private let consent: Int
  private let expires: Date

  init(token: String, outbox: Outbox) {
    self.token = token
    origin = outbox.origin
    account = outbox.account
    client = outbox.client
    consent = outbox.consent
    expires = outbox.expires
  }

  private func validate(_ box: Outbox) throws {
    guard box.origin == origin, box.account == account, box.client == client,
      box.consent == consent, box.expires == expires
    else { throw CalendarFailure.unauthorized }
  }

  func open(_ data: Data) throws -> Outbox {
    let box = try CalendarCipher(token: token).open(data)
    try validate(box)
    return box
  }

  func seal(_ box: Outbox) throws -> Data {
    try validate(box)
    return try CalendarCipher(token: token).seal(box)
  }
}

final class CalendarStore {
  private let file: URL
  private let lock: Int32
  private let item: [String: Any] = [
    kSecClass as String: kSecClassGenericPassword,
    kSecAttrService as String: "DoctorineCalendar",
    kSecAttrAccount as String: "calendar-device-v1",
  ]

  init() throws {
    let directory = URL.applicationSupportDirectory.appending(
      path: "DoctorineCalendar", directoryHint: .isDirectory)
    try FileManager.default.createDirectory(
      at: directory, withIntermediateDirectories: true,
      attributes: [.posixPermissions: 0o700])
    file = directory.appending(path: "queue.v1")
    let fd = Darwin.open(directory.path, O_RDONLY | O_DIRECTORY | O_NOFOLLOW | O_CLOEXEC)
    guard fd >= 0 else { throw CalendarFailure.unavailable }
    guard flock(fd, LOCK_EX | LOCK_NB) == 0 else {
      close(fd)
      throw CalendarFailure.conflict
    }
    lock = fd
  }

  deinit { close(lock) }

  func pair(_ outbox: Outbox, token: String) throws {
    guard !FileManager.default.fileExists(atPath: file.path),
      Upload.isDeviceKey(token)
    else { throw CalendarFailure.invalidSelection }
    let pairing = CalendarPairing(token: token, outbox: outbox)
    var attrs = item
    attrs[kSecValueData as String] = try JSONEncoder().encode(pairing)
    attrs[kSecAttrAccessible as String] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
    guard SecItemAdd(attrs as CFDictionary, nil) == errSecSuccess else {
      throw CalendarFailure.unavailable
    }
    try save(outbox, pairing: pairing)
  }

  func load() throws -> (Outbox, CalendarPairing) {
    var query = item
    query[kSecReturnData as String] = true
    var result: CFTypeRef?
    guard SecItemCopyMatching(query as CFDictionary, &result) == errSecSuccess,
      let data = result as? Data
    else {
      throw CalendarFailure.unauthorized
    }
    let pairing = try JSONDecoder().decode(CalendarPairing.self, from: data)
    return (try pairing.open(Data(contentsOf: file)), pairing)
  }

  func save(_ outbox: Outbox, pairing: CalendarPairing) throws {
    try pairing.seal(outbox).write(to: file, options: .atomic)
  }

  func erase() throws {
    let result = SecItemDelete(item as CFDictionary)
    guard result == errSecSuccess || result == errSecItemNotFound else {
      throw CalendarFailure.unavailable
    }
    if FileManager.default.fileExists(atPath: file.path) {
      try FileManager.default.removeItem(at: file)
    }
  }
}
