import Foundation
import Security

struct Credential: Codable {
  let grant: Grant
  let token: String
}

final class Storage {
  private let file: URL
  private let lock: FileHandle
  private let query: [String: Any] = [
    kSecClass as String: kSecClassGenericPassword,
    kSecAttrService as String: "DoctorineMusic",
    kSecAttrAccount as String: "music-v1",
  ]

  init(directory: URL) throws {
    let manager = FileManager.default
    try manager.createDirectory(
      at: directory, withIntermediateDirectories: true,
      attributes: [.posixPermissions: 0o700])
    var folder = directory
    var flags = URLResourceValues()
    flags.isExcludedFromBackup = true
    try folder.setResourceValues(flags)
    file = directory.appendingPathComponent("music.json")
    let descriptor = open(directory.path, O_RDONLY | O_DIRECTORY | O_NOFOLLOW)
    guard descriptor >= 0 else { throw MusicError.locked }
    lock = FileHandle(fileDescriptor: descriptor, closeOnDealloc: true)
    guard flock(descriptor, LOCK_EX | LOCK_NB) == 0 else { throw MusicError.locked }
  }

  func pair(_ credential: Credential) throws {
    guard !FileManager.default.fileExists(atPath: file.path) else { throw MusicError.locked }
    var item = query
    item[kSecValueData as String] = try JSONEncoder().encode(credential)
    item[kSecAttrAccessible as String] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
    guard SecItemAdd(item as CFDictionary, nil) == errSecSuccess else { throw MusicError.locked }
    try save(MusicQueue(grant: credential.grant))
  }

  func read() throws -> (MusicQueue, Credential) {
    let queue = try JSONDecoder().decode(MusicQueue.self, from: Data(contentsOf: file))
    var request = query
    request[kSecReturnData as String] = true
    var result: CFTypeRef?
    guard SecItemCopyMatching(request as CFDictionary, &result) == errSecSuccess,
      let data = result as? Data
    else { throw MusicError.locked }
    let credential = try JSONDecoder().decode(Credential.self, from: data)
    guard queue.grant == credential.grant else { throw MusicError.unpaired }
    return (queue, credential)
  }

  func save(_ queue: MusicQueue) throws {
    try JSONEncoder().encode(queue).write(to: file, options: .atomic)
  }

  func forget() throws {
    let status = SecItemDelete(query as CFDictionary)
    guard status == errSecSuccess || status == errSecItemNotFound else { throw MusicError.locked }
    if FileManager.default.fileExists(atPath: file.path) {
      try FileManager.default.removeItem(at: file)
    }
  }
}
