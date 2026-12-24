import Foundation
import Security

enum Storage {
  static func lock() throws -> Int32 {
    let path = URL.applicationSupportDirectory.appending(
      path: "DoctorineMovies", directoryHint: .isDirectory)
    try FileManager.default.createDirectory(
      at: path, withIntermediateDirectories: true,
      attributes: [.posixPermissions: 0o700])
    let fd = open(path.path, O_RDONLY | O_DIRECTORY | O_NOFOLLOW)
    guard fd >= 0 else { throw MovieError.storage }
    guard flock(fd, LOCK_EX | LOCK_NB) == 0 else {
      close(fd)
      throw MovieError.busy
    }
    return fd
  }

  private static func query(_ name: String) -> [String: Any] {
    [
      kSecClass as String: kSecClassGenericPassword,
      kSecAttrService as String: "DoctorineMovies.v1",
      kSecAttrAccount as String: name,
      kSecAttrSynchronizable as String: false,
    ]
  }

  static func load<T: Decodable>(_ name: String, as type: T.Type) throws -> T? {
    var request = query(name)
    request[kSecReturnData as String] = true
    var value: CFTypeRef?
    let status = SecItemCopyMatching(request as CFDictionary, &value)
    if status == errSecItemNotFound { return nil }
    guard status == errSecSuccess, let bytes = value as? Data,
      let result = try? JSONDecoder().decode(type, from: bytes)
    else { throw MovieError.storage }
    return result
  }

  static func create<T: Encodable>(_ name: String, _ value: T) throws {
    var request = query(name)
    request[kSecAttrAccessible as String] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
    request[kSecValueData as String] = try JSONEncoder().encode(value)
    guard SecItemAdd(request as CFDictionary, nil) == errSecSuccess else {
      throw MovieError.storage
    }
  }

  static func save(_ queue: Queue) throws {
    let changes = [kSecValueData as String: try JSONEncoder().encode(queue)]
    guard SecItemUpdate(query("queue") as CFDictionary, changes as CFDictionary) == errSecSuccess
    else { throw MovieError.storage }
  }

  static func remove(delete: (CFDictionary) -> OSStatus = SecItemDelete) throws {
    for name in ["pairing", "queue"] {
      let status = delete(query(name) as CFDictionary)
      guard status == errSecSuccess || status == errSecItemNotFound else {
        throw MovieError.storage
      }
    }
  }
}
