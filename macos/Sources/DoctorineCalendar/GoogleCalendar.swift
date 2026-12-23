import CryptoKit
import Foundation

extension Data {
  fileprivate var base64URL: String {
    base64EncodedString().replacingOccurrences(of: "+", with: "-")
      .replacingOccurrences(of: "/", with: "_").replacingOccurrences(of: "=", with: "")
  }
}

struct DesktopClient: Decodable {
  let installed: Registration
  struct Registration: Decodable {
    let clientID: String
    let clientSecret: String?
    enum CodingKeys: String, CodingKey {
      case clientID = "client_id"
      case clientSecret = "client_secret"
    }
  }
}

struct Authorization {
  static let scope = "https://www.googleapis.com/auth/calendar.events.readonly"
  let client: DesktopClient.Registration
  let redirect: String
  let state: String
  let verifier: String

  init(client: DesktopClient.Registration, port: UInt16) throws {
    guard !client.clientID.isEmpty, port != 0 else { throw CalendarFailure.invalidSelection }
    self.client = client
    redirect = "http://127.0.0.1:\(port)/"
    state = SymmetricKey(size: .bits256).withUnsafeBytes { Data($0).base64URL }
    verifier = SymmetricKey(size: .bits256).withUnsafeBytes { Data($0).base64URL }
  }

  var request: URL {
    var url = URLComponents(string: "https://accounts.google.com/o/oauth2/v2/auth")!
    url.queryItems = [
      URLQueryItem(name: "client_id", value: client.clientID),
      URLQueryItem(name: "redirect_uri", value: redirect),
      URLQueryItem(name: "response_type", value: "code"),
      URLQueryItem(name: "scope", value: Self.scope),
      URLQueryItem(name: "state", value: state),
      URLQueryItem(name: "prompt", value: "select_account"),
      URLQueryItem(
        name: "code_challenge", value: Data(SHA256.hash(data: Data(verifier.utf8))).base64URL),
      URLQueryItem(name: "code_challenge_method", value: "S256"),
    ]
    return url.url!
  }

  func exchange(code: String, send: GoogleCalendar.Transport) async throws -> String {
    struct Response: Decodable {
      let accessToken: String
      let tokenType: String
      let scope: String
      enum CodingKeys: String, CodingKey {
        case accessToken = "access_token"
        case tokenType = "token_type"
        case scope
      }
    }
    var params = [
      "client_id": client.clientID, "redirect_uri": redirect, "code": code,
      "grant_type": "authorization_code", "code_verifier": verifier,
    ]
    params["client_secret"] = client.clientSecret
    var form = URLComponents()
    form.queryItems = params.map { URLQueryItem(name: $0.key, value: $0.value) }
    var request = URLRequest(url: URL(string: "https://oauth2.googleapis.com/token")!)
    request.httpMethod = "POST"
    request.httpBody = Data(
      form.percentEncodedQuery!.replacingOccurrences(of: "+", with: "%2B").utf8)
    request.setValue("application/x-www-form-urlencoded", forHTTPHeaderField: "Content-Type")
    let response = try JSONDecoder().decode(Response.self, from: await send(request))
    guard response.tokenType.lowercased() == "bearer", response.scope == Self.scope,
      !response.accessToken.isEmpty
    else { throw CalendarFailure.unauthorized }
    return response.accessToken
  }
}

private final class NoRedirect: NSObject, URLSessionTaskDelegate {
  func urlSession(
    _ session: URLSession, task: URLSessionTask,
    willPerformHTTPRedirection response: HTTPURLResponse, newRequest request: URLRequest
  ) async -> URLRequest? { nil }
}

struct GoogleCalendar {
  typealias Transport = (URLRequest) async throws -> Data

  static func send(_ request: URLRequest) async throws -> Data {
    let options = URLSessionConfiguration.ephemeral
    options.urlCache = nil
    options.httpCookieStorage = nil
    options.urlCredentialStorage = nil
    options.timeoutIntervalForResource = 60
    let session = URLSession(configuration: options, delegate: NoRedirect(), delegateQueue: nil)
    defer { session.invalidateAndCancel() }
    let (body, response) = try await session.data(for: request)
    guard (response as? HTTPURLResponse)?.statusCode == 200 else {
      throw CalendarFailure.unavailable
    }
    return body
  }

  static func preview(
    token: String, calendars: [String], window: Window,
    send: Transport
  ) async throws -> [DayTotal] {
    let selected = Set(calendars.map { $0.trimmingCharacters(in: .whitespacesAndNewlines) })
    guard (1...10).contains(selected.count), !token.isEmpty else {
      throw CalendarFailure.invalidSelection
    }
    var totals = CalendarTotals(window: window)
    let fields =
      "nextPageToken,items(status,iCalUID,originalStartTime(date,dateTime),start(date,dateTime),end(date,dateTime),endTimeUnspecified,transparency,eventType)"
    for calendar in selected.sorted() {
      guard !["", ".", ".."].contains(calendar),
        let id = calendar.addingPercentEncoding(withAllowedCharacters: .alphanumerics)
      else {
        throw CalendarFailure.invalidSelection
      }
      var url = URLComponents(
        string: "https://www.googleapis.com/calendar/v3/calendars/\(id)/events")!
      let iso = ISO8601DateFormatter()
      // Google filters floating all-day events in the source calendar's zone.
      let params = [
        URLQueryItem(name: "fields", value: fields),
        URLQueryItem(name: "singleEvents", value: "true"),
        URLQueryItem(name: "showDeleted", value: "false"),
        URLQueryItem(name: "timeZone", value: window.zone.identifier),
        URLQueryItem(
          name: "timeMin",
          value: iso.string(from: window.days.first!.start.addingTimeInterval(-172800))),
        URLQueryItem(
          name: "timeMax", value: iso.string(from: window.days.last!.end.addingTimeInterval(172800))
        ),
      ]
      var seen = Set<String>()
      url.queryItems = params
      while true {
        try Task.checkCancellation()
        url.percentEncodedQuery = url.percentEncodedQuery?.replacingOccurrences(
          of: "+", with: "%2B")
        var request = URLRequest(url: url.url!)
        request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        let page = try JSONDecoder().decode(EventsPage.self, from: await send(request))
        try totals.add(page)
        guard let next = page.nextPageToken else { break }
        guard !next.isEmpty, seen.insert(next).inserted else { throw CalendarFailure.incomplete }
        url.queryItems = params + [URLQueryItem(name: "pageToken", value: next)]
      }
    }
    return try totals.totals()
  }
}
