import Foundation

private final class RejectRedirects: NSObject, URLSessionTaskDelegate {
  func urlSession(
    _ session: URLSession, task: URLSessionTask,
    willPerformHTTPRedirection response: HTTPURLResponse,
    newRequest request: URLRequest
  ) async -> URLRequest? { nil }
}

package enum Upload {
  package static func origin(_ text: String) -> URL? {
    guard let parts = URLComponents(string: text), parts.scheme == "https",
      let host = parts.host, !host.isEmpty, parts.user == nil, parts.password == nil,
      parts.query == nil, parts.fragment == nil, ["", "/"].contains(parts.path)
    else { return nil }
    return parts.url
  }

  package static func isDeviceKey(_ token: String) -> Bool {
    token.wholeMatch(of: /dsync_[A-Za-z0-9_-]{43}/) != nil
  }

  static func request(_ body: Data, origin: URL, token: String) -> URLRequest? {
    guard let site = Self.origin(origin.absoluteString), isDeviceKey(token) else { return nil }
    var request = URLRequest(url: site.appending(path: "api/sync/v1"))
    request.httpMethod = "POST"
    request.setValue("Bearer " + token, forHTTPHeaderField: "Authorization")
    request.setValue("application/json", forHTTPHeaderField: "Content-Type")
    request.httpBody = body
    return request
  }

  static func receipt(status: Int, data: Data) -> Int? {
    struct Receipt: Decodable { let cursor: Int }
    guard status == 200 else { return nil }
    return try? JSONDecoder().decode(Receipt.self, from: data).cursor
  }

  // Clients persist the exact bytes before sending and check the returned cursor.
  package static func send(_ body: Data, origin: URL, token: String) async -> (
    status: Int, receipt: Int?
  ) {
    let result = await sendWithDetails(body, origin: origin, token: token)
    return (result.status, result.receipt)
  }

  static func requiresHTTPS(status: Int, data: Data) -> Bool {
    status == 403 && data == Data("Device sync requires HTTPS".utf8)
  }

  package static func sendWithDetails(_ body: Data, origin: URL, token: String) async -> (
    status: Int, receipt: Int?, requiresHTTPS: Bool
  ) {
    guard let request = request(body, origin: origin, token: token) else {
      return (400, nil, false)
    }
    let config = URLSessionConfiguration.ephemeral
    config.httpCookieStorage = nil
    config.urlCredentialStorage = nil
    config.urlCache = nil
    config.timeoutIntervalForResource = 30
    let session = URLSession(configuration: config, delegate: RejectRedirects(), delegateQueue: nil)
    defer { session.invalidateAndCancel() }
    do {
      let (data, response) = try await session.data(for: request)
      let status = (response as? HTTPURLResponse)?.statusCode ?? 0
      return (
        status, receipt(status: status, data: data), requiresHTTPS(status: status, data: data)
      )
    } catch { return (0, nil, false) }
  }
}
