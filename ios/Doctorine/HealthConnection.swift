import CryptoKit
import Foundation
import Security

struct HealthPairing: Equatable, Codable {
  let journal: Pairing
  let client: Int32

  var account: Int32 { journal.account }
  var origin: URL { journal.origin }
}

struct HealthCredentials: Codable {
  let pairing: HealthPairing
  let token: String
  let key: Data

  init(journal: Pairing, client: Int32, token: String) throws {
    guard client > 0, journal.client != client, Pairing.validKey(token) else {
      throw JournalError.invalidPairing
    }
    pairing = HealthPairing(journal: journal, client: client)
    self.token = token
    key = SymmetricKey(size: .bits256).withUnsafeBytes { Data($0) }
  }
}

protocol HealthCredentialStore {
  func insert(_ credentials: HealthCredentials) throws
  func read() throws -> HealthCredentials?
  func erase() throws
}

struct HealthKeychain: HealthCredentialStore {
  private var item: [String: Any] {
    [
      kSecClass as String: kSecClassGenericPassword,
      kSecAttrService as String: "Doctorine.healthkit.v1",
      kSecAttrAccount as String: "installation",
      kSecUseDataProtectionKeychain as String: true,
    ]
  }

  func insert(_ credentials: HealthCredentials) throws {
    // Background delivery needs the separate HealthKit key while the phone is unlocked.
    var values = item
    values[kSecAttrAccessible as String] = kSecAttrAccessibleWhenPasscodeSetThisDeviceOnly
    values[kSecValueData as String] = try JSONEncoder().encode(credentials)
    guard SecItemAdd(values as CFDictionary, nil) == errSecSuccess else {
      throw JournalError.unavailable
    }
  }

  func read() throws -> HealthCredentials? {
    var query = item
    query[kSecReturnData as String] = true
    var value: CFTypeRef?
    let status = SecItemCopyMatching(query as CFDictionary, &value)
    if status == errSecItemNotFound { return nil }
    guard status == errSecSuccess, let data = value as? Data else {
      throw JournalError.unavailable
    }
    return try JSONDecoder().decode(HealthCredentials.self, from: data)
  }

  func erase() throws {
    let status = SecItemDelete(item as CFDictionary)
    guard status == errSecSuccess || status == errSecItemNotFound else {
      throw JournalError.unavailable
    }
  }
}
