import AppKit
import Darwin
import Foundation

struct Loopback {
  static func callback(_ request: String, authorization: Authorization) throws -> String {
    let lines = request.components(separatedBy: "\r\n")
    let parts = lines[0].split(separator: " ")
    let hosts = lines.filter { $0.lowercased().hasPrefix("host:") }
    guard parts.count == 3, parts[0] == "GET", parts[2] == "HTTP/1.1",
      hosts.count == 1, parts[1].hasPrefix("/?"),
      "http://" + hosts[0].dropFirst(5).trimmingCharacters(in: .whitespaces) + "/"
        == authorization.redirect,
      let fields = URLComponents(string: String(parts[1]))?.queryItems,
      !fields.contains(where: { $0.name == "error" })
    else { throw CalendarFailure.unauthorized }
    let states = fields.filter { $0.name == "state" }
    let codes = fields.filter { $0.name == "code" }
    guard states.count == 1, states[0].value == authorization.state,
      codes.count == 1, let code = codes[0].value, !code.isEmpty
    else { throw CalendarFailure.unauthorized }
    return code
  }

  private static func bindLocal(_ fd: Int32) throws -> UInt16 {
    var address = sockaddr_in()
    address.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
    address.sin_family = sa_family_t(AF_INET)
    address.sin_addr.s_addr = inet_addr("127.0.0.1")
    var length = socklen_t(MemoryLayout<sockaddr_in>.size)
    let ready = withUnsafeMutablePointer(to: &address) {
      $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
        Darwin.bind(fd, $0, length) == 0 && getsockname(fd, $0, &length) == 0
      }
    }
    guard ready, listen(fd, 1) == 0, fcntl(fd, F_SETFL, O_NONBLOCK) == 0 else {
      throw CalendarFailure.unavailable
    }
    return UInt16(bigEndian: address.sin_port)
  }

  // A browser can open a speculative connection before sending the real callback.
  static func header(until deadline: ContinuousClock.Instant, read: () -> Data?) async throws
    -> String?
  {
    let end = min(deadline, ContinuousClock.now + .seconds(2))
    var bytes = Data()
    while ContinuousClock.now < end {
      try Task.checkCancellation()
      guard let chunk = read() else {
        try await Task.sleep(
          until: min(end, ContinuousClock.now + .milliseconds(50)), clock: .continuous)
        continue
      }
      guard !chunk.isEmpty, bytes.count + chunk.count <= 16384 else { return nil }
      bytes.append(chunk)
      if bytes.range(of: Data("\r\n\r\n".utf8)) != nil {
        return String(decoding: bytes, as: UTF8.self)
      }
    }
    return nil
  }

  static func signIn(
    client: DesktopClient.Registration,
    timeout: Duration = .seconds(180),
    open: (URL) throws -> Void
  ) async throws -> (Authorization, String) {
    let listener = socket(AF_INET, SOCK_STREAM, 0)
    guard listener >= 0 else { throw CalendarFailure.unavailable }
    defer { close(listener) }
    let authorization = try Authorization(client: client, port: bindLocal(listener))
    let deadline = ContinuousClock.now + timeout
    try Task.checkCancellation()
    try open(authorization.request)
    while ContinuousClock.now < deadline {
      try Task.checkCancellation()
      let fd = accept(listener, nil, nil)
      if fd >= 0 {
        defer { close(fd) }
        guard fcntl(fd, F_SETFL, O_NONBLOCK) == 0 else { throw CalendarFailure.unavailable }
        var buffer = [UInt8](repeating: 0, count: 2048)
        let request = try await header(until: deadline) {
          let count = recv(fd, &buffer, buffer.count, 0)
          if count < 0 && (errno == EAGAIN || errno == EINTR) { return nil }
          return count > 0 ? Data(buffer.prefix(count)) : Data()
        }
        guard let request else { continue }
        let code = try callback(request, authorization: authorization)
        let reply =
          "HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nCache-Control: no-store\r\nReferrer-Policy: no-referrer\r\nConnection: close\r\n\r\nReturn to the calendar client."
        var on: Int32 = 1
        if setsockopt(
          fd, SOL_SOCKET, SO_NOSIGPIPE, &on, socklen_t(MemoryLayout.size(ofValue: on))) == 0
        {
          _ = reply.withCString { Darwin.send(fd, $0, reply.utf8.count, 0) }
        }
        return (authorization, code)
      }
      guard errno == EAGAIN else { throw CalendarFailure.unavailable }
      try await Task.sleep(for: .milliseconds(50))
    }
    throw CalendarFailure.expired
  }
}
