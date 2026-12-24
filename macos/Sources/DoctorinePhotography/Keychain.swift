import Foundation
import Security

struct DeviceKey: Codable {
  let binding: UUID
  let token: String
}

struct KeychainItem<Value: Codable> {
  let name: String

  private var query: [String: Any] {
    [
      kSecClass as String: kSecClassGenericPassword,
      kSecAttrService as String: "com.doctorine.photography",
      kSecAttrAccount as String: name,
      kSecAttrSynchronizable as String: false,
    ]
  }

  func read() throws -> Value? {
    var request = query
    request[kSecReturnData as String] = true
    var item: CFTypeRef?
    let status = SecItemCopyMatching(request as CFDictionary, &item)
    if status == errSecItemNotFound { return nil }
    guard status == errSecSuccess, let data = item as? Data else {
      throw PhotographyError.unavailable
    }
    return try JSONDecoder().decode(Value.self, from: data)
  }

  func save(_ value: Value, create: Bool = false) throws {
    let data = [kSecValueData as String: try JSONEncoder().encode(value)]
    let status: OSStatus
    if create {
      var attributes = query
      attributes[kSecAttrAccessible as String] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
      attributes.merge(data) { _, value in value }
      status = SecItemAdd(attributes as CFDictionary, nil)
    } else {
      status = SecItemUpdate(query as CFDictionary, data as CFDictionary)
    }
    guard status == errSecSuccess else { throw PhotographyError.unavailable }
  }

  func remove() throws {
    let status = SecItemDelete(query as CFDictionary)
    guard status == errSecSuccess || status == errSecItemNotFound else {
      throw PhotographyError.unavailable
    }
  }
}
