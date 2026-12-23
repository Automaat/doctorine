import CryptoKit
import DoctorineSync
import Foundation
import Security

struct Pairing: Codable {
  let grant: Grant
  let token: String
  private let key: Data

  init(grant: Grant, token: String) throws {
    guard Upload.isDeviceKey(token) else {
      throw ClientError.invalidPairing
    }
    self.grant = grant
    self.token = token
    key = SymmetricKey(size: .bits256).withUnsafeBytes { Data($0) }
  }

  func seal(_ queue: Queue) throws -> Data {
    guard queue.grant == grant else { throw ClientError.mismatch }
    return try AES.GCM.seal(JSONEncoder().encode(queue), using: SymmetricKey(data: key)).combined!
  }

  func open(_ data: Data) throws -> Queue {
    let bytes = try AES.GCM.open(AES.GCM.SealedBox(combined: data), using: SymmetricKey(data: key))
    let queue = try JSONDecoder().decode(Queue.self, from: bytes)
    guard queue.grant == grant else { throw ClientError.mismatch }
    return queue
  }
}

protocol PairingStore {
  func add(_ pairing: Pairing) throws
  func read() throws -> Pairing
  func remove() throws
}

struct Keychain: PairingStore {
  private var query: [String: Any] {
    [
      kSecClass as String: kSecClassGenericPassword,
      kSecAttrService as String: "DoctorineWork",
      kSecAttrAccount as String: "work-sync",
      kSecAttrSynchronizable as String: false,
    ]
  }

  func add(_ pairing: Pairing) throws {
    var item = query
    item[kSecValueData as String] = try JSONEncoder().encode(pairing)
    item[kSecAttrAccessible as String] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
    guard SecItemAdd(item as CFDictionary, nil) == errSecSuccess else {
      throw ClientError.unavailable
    }
  }

  func read() throws -> Pairing {
    var item = query
    item[kSecReturnData as String] = true
    var result: CFTypeRef?
    guard SecItemCopyMatching(item as CFDictionary, &result) == errSecSuccess,
      let data = result as? Data
    else { throw ClientError.unavailable }
    return try JSONDecoder().decode(Pairing.self, from: data)
  }

  func remove() throws {
    let status = SecItemDelete(query as CFDictionary)
    guard status == errSecSuccess || status == errSecItemNotFound else {
      throw ClientError.unavailable
    }
  }
}

final class Storage {
  private let file: URL
  private let lock: Int32

  init(directory: URL = URL.applicationSupportDirectory.appending(path: "DoctorineWork")) throws {
    try FileManager.default.createDirectory(
      at: directory, withIntermediateDirectories: true,
      attributes: [.posixPermissions: 0o700])
    file = directory.appending(path: "queue")
    lock = Darwin.open(directory.appending(path: "lock").path, O_CREAT | O_RDWR | O_CLOEXEC, 0o600)
    guard lock >= 0 else { throw ClientError.unavailable }
    guard flock(lock, LOCK_EX | LOCK_NB) == 0 else {
      Darwin.close(lock)
      throw ClientError.unavailable
    }
  }

  deinit { Darwin.close(lock) }

  var exists: Bool { FileManager.default.fileExists(atPath: file.path) }

  func load(using pairing: Pairing) throws -> Queue {
    try pairing.open(Data(contentsOf: file))
  }

  func save(_ queue: Queue, using pairing: Pairing) throws {
    try pairing.seal(queue).write(to: file, options: .atomic)
  }

  func remove() throws {
    if exists { try FileManager.default.removeItem(at: file) }
  }
}
