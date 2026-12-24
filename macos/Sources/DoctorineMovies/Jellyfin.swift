import DoctorineSync
import Foundation

enum MovieError: Error {
  case settings, access, unavailable, storage, busy, conflict, rejected, offline, paused
}

struct Configuration: Codable, Sendable {
  let doctorine: URL
  let key: String
  let account: Int
  let client: Int
  let consent: Int
  let jellyfin: URL
  let token: String

  init(
    doctorine: String, key: String, account: Int, client: Int, consent: Int,
    jellyfin: String, token: String
  ) throws {
    guard let site = Upload.origin(doctorine), let server = Upload.origin(jellyfin),
      Upload.isDeviceKey(key), account > 0, client > 0, consent > 0,
      token.wholeMatch(of: /[A-Za-z0-9_-]{16,256}/) != nil, !token.hasPrefix("dsync_")
    else { throw MovieError.settings }
    self.doctorine = site
    self.key = key
    self.account = account
    self.client = client
    self.consent = consent
    self.jellyfin = server
    self.token = token
  }
}

private final class NoRedirect: NSObject, URLSessionTaskDelegate {
  func urlSession(
    _ session: URLSession, task: URLSessionTask,
    willPerformHTTPRedirection response: HTTPURLResponse, newRequest request: URLRequest
  ) async -> URLRequest? { nil }
}

struct Jellyfin: Sendable {
  let config: Configuration
  var read: @Sendable (URLRequest) async throws -> (Int, Data) = { request in
    let options = URLSessionConfiguration.ephemeral
    options.httpCookieStorage = nil
    options.urlCredentialStorage = nil
    options.urlCache = nil
    options.timeoutIntervalForResource = 10
    let session = URLSession(configuration: options, delegate: NoRedirect(), delegateQueue: nil)
    defer { session.invalidateAndCancel() }
    let (data, response) = try await session.data(for: request)
    return ((response as? HTTPURLResponse)?.statusCode ?? 0, data)
  }

  private func get<T: Decodable>(_ path: String) async throws -> T {
    var request = URLRequest(url: config.jellyfin.appending(path: path))
    request.setValue("MediaBrowser Token=\"\(config.token)\"", forHTTPHeaderField: "Authorization")
    guard let (status, data) = try? await read(request) else { throw MovieError.unavailable }
    if status == 401 || status == 403 { throw MovieError.access }
    guard status == 200, let value = try? JSONDecoder().decode(T.self, from: data)
    else { throw MovieError.unavailable }
    return value
  }

  func owner() async throws -> String {
    struct User: Decodable {
      struct Policy: Decodable {
        enum CodingKeys: String, CodingKey {
          case admin = "IsAdministrator"
          case controlsOthers = "EnableRemoteControlOfOtherUsers"
        }
        let admin, controlsOthers: Bool
      }
      enum CodingKeys: String, CodingKey {
        case id = "Id"
        case policy = "Policy"
      }
      let id: String
      let policy: Policy
    }
    let user: User = try await get("Users/Me")
    guard let owner = Self.identifier(user.id), !user.policy.admin, !user.policy.controlsOthers
    else { throw MovieError.access }
    return owner
  }

  private static func identifier(_ value: String?) -> String? {
    guard let id = value?.replacingOccurrences(of: "-", with: "").lowercased(),
      id.count == 32, id.allSatisfy(\.isHexDigit), id.contains(where: { $0 != "0" })
    else { return nil }
    return id
  }

  func snapshot(owner: String) async throws -> [Playback] {
    guard try await self.owner() == owner else { throw MovieError.access }
    struct Session: Decodable {
      struct Item: Decodable {
        enum CodingKeys: String, CodingKey {
          case id = "Id"
          case type = "Type"
        }
        let id, type: String?
      }
      struct State: Decodable {
        enum CodingKeys: String, CodingKey {
          case paused = "IsPaused"
          case ticks = "PositionTicks"
        }
        let paused: Bool?
        let ticks: Int64?
      }
      enum CodingKeys: String, CodingKey {
        case user = "UserId"
        case id = "Id"
        case checkIn = "LastPlaybackCheckIn"
        case item = "NowPlayingItem"
        case state = "PlayState"
      }
      let user, id, checkIn: String?
      let item: Item?
      let state: State?
    }
    let sessions: [Session] = try await get("Sessions")
    return sessions.compactMap { row in
      guard Self.identifier(row.user) == owner,
        let session = row.id, !session.isEmpty, row.item?.type == "Movie",
        let movie = Self.identifier(row.item?.id),
        let paused = row.state?.paused, let ticks = row.state?.ticks,
        ticks >= 0, let stamp = row.checkIn,
        let time = try? Date(
          stamp,
          strategy: .iso8601.year().month().day()
            .time(includingFractionalSeconds: stamp.contains(".")).timeZone(separator: .colon))
      else { return nil }
      return Playback(
        session: session, movie: movie, time: time, paused: paused,
        position: Double(ticks) / 10_000_000)
    }
  }
}
