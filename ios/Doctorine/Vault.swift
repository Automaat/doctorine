import CryptoKit
import Foundation
import LocalAuthentication
import Security

struct Credentials: Codable {
  let pairing: Pairing
  let token: String
  let key: Data

  init(pairing: Pairing, token: String) throws {
    guard Pairing.validKey(token) else { throw JournalError.invalidPairing }
    self.pairing = pairing
    self.token = token
    key = SymmetricKey(size: .bits256).withUnsafeBytes { Data($0) }
  }
}

protocol CredentialStore {
  func insert(_ credentials: Credentials) throws
  func read(using context: LAContext) throws -> Credentials?
  func erase() throws
}

struct Keychain: CredentialStore {
  private var item: [String: Any] {
    [
      kSecClass as String: kSecClassGenericPassword,
      kSecAttrService as String: "Doctorine.journal.v1",
      kSecAttrAccount as String: "installation",
      kSecUseDataProtectionKeychain as String: true,
    ]
  }

  func insert(_ credentials: Credentials) throws {
    guard
      let access = SecAccessControlCreateWithFlags(
        nil,
        kSecAttrAccessibleWhenPasscodeSetThisDeviceOnly, .userPresence, nil)
    else { throw JournalError.unavailable }
    var values = item
    values[kSecAttrAccessControl as String] = access
    values[kSecValueData as String] = try JSONEncoder().encode(credentials)
    guard SecItemAdd(values as CFDictionary, nil) == errSecSuccess else {
      throw JournalError.unavailable
    }
  }

  func read(using context: LAContext) throws -> Credentials? {
    var query = item
    query[kSecUseAuthenticationContext as String] = context
    query[kSecReturnData as String] = true
    var value: CFTypeRef?
    let status = SecItemCopyMatching(query as CFDictionary, &value)
    if status == errSecItemNotFound { return nil }
    guard status == errSecSuccess, let data = value as? Data else {
      throw JournalError.unavailable
    }
    return try JSONDecoder().decode(Credentials.self, from: data)
  }

  func erase() throws {
    let status = SecItemDelete(item as CFDictionary)
    guard status == errSecSuccess || status == errSecItemNotFound else {
      throw JournalError.unavailable
    }
  }
}

struct Vault {
  let directory: URL
  var file: URL { directory.appendingPathComponent("journal") }
  var exists: Bool { FileManager.default.fileExists(atPath: file.path) }

  func load(_ credentials: Credentials) throws -> Journal {
    let box = try AES.GCM.SealedBox(combined: Data(contentsOf: file))
    let data = try AES.GCM.open(box, using: SymmetricKey(data: credentials.key))
    let journal = try JSONDecoder().decode(Journal.self, from: data)
    guard journal.pairing == credentials.pairing else { throw JournalError.invalidPairing }
    return journal
  }

  func persist(_ journal: Journal, using credentials: Credentials) throws {
    guard journal.pairing == credentials.pairing else { throw JournalError.invalidPairing }
    var folder = directory
    try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
    var flags = URLResourceValues()
    flags.isExcludedFromBackup = true
    try folder.setResourceValues(flags)
    let data = try JSONEncoder().encode(journal)
    let box = try AES.GCM.seal(data, using: SymmetricKey(data: credentials.key))
    guard let encrypted = box.combined else { throw JournalError.unavailable }
    var options: Data.WritingOptions = .atomic
    #if os(iOS) && !targetEnvironment(simulator)
      options.insert(.completeFileProtection)
    #endif
    try encrypted.write(to: file, options: options)
  }

  func erase() throws {
    if exists { try FileManager.default.removeItem(at: file) }
  }
}
