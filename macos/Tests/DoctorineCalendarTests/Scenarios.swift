import CryptoKit
import Darwin
import DoctorineSync
import Foundation

@testable import DoctorineCalendar

private struct Failed: Error {
  let line: UInt
}

private func check(_ condition: Bool, line: UInt = #line) throws {
  if !condition { throw Failed(line: line) }
}

private func rejects(line: UInt = #line, _ operation: () async throws -> Void) async throws {
  do { try await operation() } catch is Failed { throw Failed(line: line) } catch { return }
  throw Failed(line: line)
}

private let now = Date(timeIntervalSince1970: 1)
private let origin = URL(string: "https://example.invalid")!
private let one =
  #"{"status":"confirmed","iCalUID":"synthetic-series","originalStartTime":{"dateTime":"2026-03-07T21:00:00Z"},"start":{"dateTime":"2026-03-08T23:00:00Z"},"end":{"dateTime":"2026-03-09T01:00:00Z"},"summary":"private-title","description":"private-note","attendees":[{"email":"private-address"}],"location":"private-place","hangoutLink":"private-link"}"#

private func box() -> Outbox {
  Outbox(origin: origin, account: 7, client: 8, consent: 3, expires: now.addingTimeInterval(3600))
}

private func preview(
  _ pages: [String], calendars: [String] = ["primary"],
  window: Window? = nil
) async throws -> [DayTotal] {
  var remaining = pages
  var ids = Set(calendars).sorted()
  var pageToken: String?
  let range = try window ?? Window(from: "2026-03-08", through: "2026-03-09", zone: .gmt)
  let rows = try await GoogleCalendar.preview(
    token: "synthetic", calendars: calendars, window: range
  ) { request in
    let url = request.url!
    let params = URLComponents(url: url, resolvingAgainstBaseURL: false)!.queryItems!
    try check(url.host == "www.googleapis.com" && url.scheme == "https")
    guard let id = ids.first else { throw Failed(line: #line) }
    try check(url.path == "/calendar/v3/calendars/\(id)/events")
    try check(
      params.filter { $0.name == "pageToken" }.compactMap(\.value) == [pageToken].compactMap { $0 })
    try check(!url.absoluteString.contains("+"))
    try check(params.contains(URLQueryItem(name: "timeZone", value: range.zone.identifier)))
    try check(request.value(forHTTPHeaderField: "Authorization") == "Bearer synthetic")
    try check(params.contains(URLQueryItem(name: "singleEvents", value: "true")))
    try check(params.contains(URLQueryItem(name: "showDeleted", value: "false")))
    let fields =
      "nextPageToken,items(status,iCalUID,originalStartTime(date,dateTime),start(date,dateTime),end(date,dateTime),endTimeUnspecified,transparency,eventType)"
    try check(
      params.filter { $0.name == "fields" } == [URLQueryItem(name: "fields", value: fields)])
    guard !remaining.isEmpty else { throw CalendarFailure.unavailable }
    let response = Data(remaining.removeFirst().utf8)
    pageToken =
      (try? JSONSerialization.jsonObject(with: response) as? [String: Any])?["nextPageToken"]
      as? String
    if pageToken == nil { ids.removeFirst() }
    return response
  }
  try check(remaining.isEmpty && ids.isEmpty)
  return rows
}

enum Scenarios {
  static func speculativePeers() async throws {
    let empty = try await Loopback.header(until: .now + .seconds(1)) { Data() }
    try check(empty == nil)
    let idle = try await Loopback.header(until: .now + .milliseconds(5)) { nil }
    try check(idle == nil)
    let client = DesktopClient.Registration(clientID: "synthetic", clientSecret: nil)
    let auth = try Authorization(client: client, port: 43210)
    var chunks = [
      "GET /?code=example&state=\(auth.state) HTTP/1.1\r\n", "Host: 127.0.0.1:43210\r\n\r\n",
    ]
    let valid = try await Loopback.header(until: .now + .seconds(1)) {
      chunks.isEmpty ? Data() : Data(chunks.removeFirst().utf8)
    }
    try check(Loopback.callback(valid ?? "", authorization: auth) == "example")
  }

  static func eventBoundaries() async throws {
    let zero =
      #"{"status":"confirmed","iCalUID":"instant","start":{"dateTime":"2026-03-08T11:00:00Z"},"end":{"dateTime":"2026-03-08T11:00:00Z"}}"#
    let padding = zero.replacingOccurrences(of: "03-08", with: "03-07").replacingOccurrences(
      of: "instant", with: "outside")
    let negative = zero.replacingOccurrences(
      of: #""end":{"dateTime":"2026-03-08T11"#, with: #""end":{"dateTime":"2026-03-08T10"#)
    let zone = TimeZone(identifier: "Etc/GMT+5")!
    let window = try Window(from: "2026-03-08", through: "2026-03-08", zone: zone)
    let totals = try await preview(
      [
        #"{"items":[\#(zero),\#(padding)],"nextPageToken":"Ab+c/d=="}"#,
        #"{"items":[]}"#, #"{"items":[\#(one)]}"#,
      ], calendars: ["primary", "other", "primary"], window: window)
    try check(totals.first?.values == ["meetings": 2, "busy_seconds": 7200])
    try await rejects { _ = try await preview([#"{"items":[\#(negative)]}"#]) }
  }

  private static func loopback(_ client: DesktopClient.Registration) async throws {
    let peer = socket(AF_INET, SOCK_STREAM, 0)
    try check(peer >= 0)
    defer { close(peer) }
    let (auth, code) = try await Loopback.signIn(client: client, timeout: .seconds(2)) { url in
      let query = URLComponents(url: url, resolvingAgainstBaseURL: false)!.queryItems!
      let redirect = URL(string: query.first { $0.name == "redirect_uri" }!.value!)!
      let state = query.first { $0.name == "state" }!.value!
      try check(redirect.host == "127.0.0.1" && redirect.port! > 0)
      var address = sockaddr_in()
      address.sin_len = UInt8(MemoryLayout<sockaddr_in>.size)
      address.sin_family = sa_family_t(AF_INET)
      address.sin_addr.s_addr = inet_addr("127.0.0.1")
      address.sin_port = UInt16(redirect.port!).bigEndian
      let connected = withUnsafePointer(to: &address) {
        $0.withMemoryRebound(to: sockaddr.self, capacity: 1) {
          Darwin.connect(peer, $0, socklen_t(MemoryLayout<sockaddr_in>.size))
        }
      }
      try check(connected == 0)
      let request =
        "GET /?code=synthetic&state=\(state) HTTP/1.1\r\nHost: 127.0.0.1:\(redirect.port!)\r\n\r\n"
      try check(
        request.withCString { Darwin.send(peer, $0, request.utf8.count, 0) } == request.utf8.count)
    }
    try check(code == "synthetic" && auth.redirect.hasPrefix("http://127.0.0.1:"))
    var buffer = [UInt8](repeating: 0, count: 1024)
    var timeout = timeval(tv_sec: 2, tv_usec: 0)
    try check(
      setsockopt(peer, SOL_SOCKET, SO_RCVTIMEO, &timeout, socklen_t(MemoryLayout<timeval>.size))
        == 0)
    let count = recv(peer, &buffer, buffer.count, MSG_WAITALL)
    try check(count > 0 && !String(decoding: buffer, as: UTF8.self).contains("synthetic"))
    try check(recv(peer, &buffer, buffer.count, 0) == 0)
  }

  static func authorization() async throws {
    let client = try JSONDecoder().decode(
      DesktopClient.self,
      from: Data(#"{"installed":{"client_id":"fixture","client_secret":"credential"}}"#.utf8)
    ).installed
    try await loopback(client)
    let auth = try Authorization(client: client, port: 43210)
    let query = URLComponents(url: auth.request, resolvingAgainstBaseURL: false)!.queryItems!
    let challenge = Data(SHA256.hash(data: Data(auth.verifier.utf8))).base64EncodedString()
      .replacingOccurrences(of: "+", with: "-").replacingOccurrences(of: "/", with: "_")
      .replacingOccurrences(of: "=", with: "")
    try check(query.contains(URLQueryItem(name: "code_challenge", value: challenge)))
    try check(query.contains(URLQueryItem(name: "code_challenge_method", value: "S256")))
    try check(query.contains(URLQueryItem(name: "scope", value: Authorization.scope)))
    try check(
      !auth.request.absoluteString.contains(auth.verifier)
        && !auth.request.absoluteString.contains("credential"))
    let valid = "GET /?code=example&state=\(auth.state) HTTP/1.1\r\nHost: 127.0.0.1:43210\r\n\r\n"
    try check(Loopback.callback(valid, authorization: auth) == "example")
    for bad in [
      valid.replacingOccurrences(of: auth.state, with: "wrong"),
      valid.replacingOccurrences(of: "127.0.0.1", with: "example.invalid"),
      valid.replacingOccurrences(of: "code=", with: "error=denied&code="),
      valid.replacingOccurrences(of: "code=", with: "code=duplicate&code="),
    ] {
      try await rejects { _ = try Loopback.callback(bad, authorization: auth) }
    }
    let token = try await auth.exchange(code: "test+code") { request in
      try check(request.url?.absoluteString == "https://oauth2.googleapis.com/token")
      try check(request.httpMethod == "POST")
      let body = String(decoding: request.httpBody!, as: UTF8.self)
      try check(
        body.contains("code_verifier=" + auth.verifier) && body.contains("code=test%2Bcode"))
      return Data(
        #"{"access_token":"fake","scope":"\#(Authorization.scope)","token_type":"Bearer"}"#.utf8)
    }
    try check(token == "fake")
    try await rejects {
      _ = try await auth.exchange(code: "test") { _ in
        Data(#"{"access_token":"fake","scope":"other","token_type":"Bearer"}"#.utf8)
      }
    }
    try await rejects {
      _ = try await Loopback.signIn(client: client, timeout: .milliseconds(5)) { url in
        let redirect = URLComponents(url: url, resolvingAgainstBaseURL: false)!.queryItems!.first {
          $0.name == "redirect_uri"
        }!
        try check(redirect.value!.hasPrefix("http://127.0.0.1:"))
      }
    }
    let cancelled = Task {
      try await Loopback.signIn(client: client, timeout: .seconds(1)) { _ in
        withUnsafeCurrentTask { $0?.cancel() }
      }
    }
    do {
      _ = try await cancelled.value
      throw Failed(line: #line)
    } catch is CancellationError {}
  }
  static func providerToUI() async throws {
    let second =
      #"{"status":"confirmed","iCalUID":"synthetic-series","originalStartTime":{"dateTime":"2026-03-08T22:00:00Z"},"start":{"dateTime":"2026-03-08T22:00:00Z"},"end":{"dateTime":"2026-03-08T23:30:00Z"}}"#
    let duplicate = one.replacingOccurrences(of: "21:00:00Z", with: "22:00:00+01:00")
    var rows = try await preview(
      [
        #"{"items":[\#(one)],"nextPageToken":"two"}"#,
        #"{"items":[\#(second),{"status":"cancelled"}]}"#,
        #"{"items":[\#(duplicate)]}"#,
      ], calendars: ["primary", "other", "primary"])
    rows[0].values["leave"] = 0
    rows[0].values["workday"] = 1
    var state = box()
    try state.enqueue(rows, now: now)
    let data = state.pending!.body
    let actual = try JSONSerialization.jsonObject(with: data) as! NSDictionary
    var root = URL(fileURLWithPath: #filePath).resolvingSymlinksInPath()
    for _ in 0..<4 { root.deleteLastPathComponent() }
    let fixture = try Data(
      contentsOf: root.appending(path: "src/routes/settings/calendar/synthetic.json"))
    let aggregates = try JSONSerialization.jsonObject(with: fixture)
    try check(actual.isEqual(to: ["account_id": 7, "cursor": 0, "aggregates": aggregates]))
    try check(!String(decoding: JSONEncoder().encode(state), as: UTF8.self).contains("private-"))
  }

  static func repeatedMidnight() async throws {
    for (name, before, fold, after) in [
      ("Atlantic/Azores", "2026-10-24", "2026-10-25", "2026-10-26"),
      ("America/Havana", "2025-11-01", "2025-11-02", "2025-11-03"),
    ] {
      let zone = TimeZone(identifier: name)!
      let window = try Window(from: before, through: after, zone: zone)
      for (start, end, expected) in [(before, fold, [86400, 0, 0]), (fold, after, [0, 90000, 0])] {
        let rows = try await preview(
          [
            #"{"items":[{"status":"confirmed","iCalUID":"all","start":{"date":"\#(start)"},"end":{"date":"\#(end)"}}]}"#
          ], window: window)
        try check(rows.map(\.day) == [before, fold, after])
        try check(rows.map(\.values) == expected.map { ["meetings": 0, "busy_seconds": $0] })
      }
    }
  }

  static func emptyPages() async throws {
    let empty = #"{"items":[]}"#
    let more = #"{"items":[],"nextPageToken":"two"}"#
    let rows = try await preview([empty])
    try check(rows.map(\.day) == ["2026-03-08", "2026-03-09"])
    try check(rows.allSatisfy { $0.values == ["meetings": 0, "busy_seconds": 0] })
    let paged = try await preview([more, #"{"items":[\#(one)]}"#])
    try check(
      paged.map(\.values) == [
        ["meetings": 1, "busy_seconds": 3600], ["meetings": 0, "busy_seconds": 3600],
      ])

    for body in [
      "{}", #"{"nextPageToken":"two"}"#, #"{"error":{"code":403}}"#,
      #"{"error":{"code":403},"items":[]}"#, #"{"kind":"calendar#calendarList","items":[]}"#,
      #"{"items":null}"#, #"{"items":{}}"#, #"{"items":[null]}"#,
      #"{"items":[],"nextPageToken":null}"#, #"{"items":[],"nextPageToken":42}"#,
      #"{"items":[],"nextPageToken":""}"#, #"{"items":[],"nextPageToken":" "}"#,
      #"{"items":[],"nextPageToken":"one","nextPageToken":"two"}"#,
    ] {
      try await rejects { _ = try EventsPage.decode(Data(body.utf8)) }
    }
    let populated = #"{"items":[\#(one)],"nextPageToken":"two"}"#
    for malformed in [
      #"{"items":[],}"#, "{\"items\":[], \n\t}",
      #"{"items":[{"status":"cancelled"}, ]}"#,
      #"{"items":[{"status":"cancelled",}]}"#,
      #"{"items":[],"items":[\#(one)]}"#,
      #"{"items":[\#(one)],"it\u0065ms":[]}"#,
    ] {
      try await rejects { _ = try await preview([malformed]) }
      try await rejects { _ = try await preview([populated, malformed]) }
    }
    let escaped = #"{"nextPageToken":"a\"b\\c:,}[]","items":[]}"#
    let continued = try await preview([escaped, #"{"items":[\#(one)]}"#])
    try check(continued == paged)
    try await rejects { _ = try await preview([more, more, empty]) }
    try await rejects { _ = try await preview([more, "{}"]) }
    try await rejects { _ = try await preview([empty, "{}"], calendars: ["primary", "other"]) }
  }

  static func snapshots() async throws {
    for (start, end, offset, seconds) in [
      ("2026-03-08", "2026-03-09", -300, 82800), ("2026-11-01", "2026-11-02", -240, 90000),
    ] {
      let zone = TimeZone(identifier: "America/New_York")!
      let window = try Window(from: start, through: end, zone: zone)
      let rows = try await preview(
        [
          #"{"items":[{"status":"confirmed","iCalUID":"all","start":{"date":"\#(start)"},"end":{"date":"\#(end)"}}]}"#
        ], window: window)
      try check(
        rows[0].offset == offset && rows[0].values == ["meetings": 0, "busy_seconds": seconds])
      try check(rows[1].values == ["meetings": 0, "busy_seconds": 0])
    }
    let free = one.replacingOccurrences(
      of: #""status""#, with: #""transparency":"transparent","status""#)
    let empty = try await preview([#"{"items":[\#(free),{"status":"cancelled"}]}"#])
    try check(empty.allSatisfy { $0.values == ["meetings": 0, "busy_seconds": 0] })
    let changed = one.replacingOccurrences(of: "23:00:00Z", with: "23:30:00Z")
    let revised = try await preview([#"{"items":[\#(changed)]}"#])
    try check(revised[0].values["busy_seconds"] == 1800)
    try await rejects { _ = try await preview([#"{"items":[\#(one),\#(changed)]}"#]) }
    try await rejects { _ = try await preview([#"{"items":[],"nextPageToken":"missing"}"#]) }
    try await rejects { _ = try await preview([#"{"items":[{"status":"confirmed"}]}"#]) }
    try await rejects { _ = try await preview([], calendars: []) }
  }

  static func retry() async throws {
    var state = box()
    var rows = try await preview([#"{"items":[\#(one)]}"#])
    try state.enqueue(rows, now: now)
    let body = state.pending!.body
    let cipher = CalendarCipher(token: "synthetic")
    var durable = try cipher.seal(state)
    try check(durable.range(of: body) == nil)
    try await rejects { _ = try CalendarCipher(token: "new device").open(durable) }
    var restarted = try cipher.open(durable)
    try check(restarted.pending?.attempted == false)
    try await restarted.upload(
      now: now, persist: { durable = try cipher.seal($0) },
      send: {
        request, target in
        guard request == body, target == origin,
          (try? cipher.open(durable).pending?.attempted) == true
        else {
          return (403, nil)
        }
        return (0, nil)
      })
    var uncertain = try cipher.open(durable)
    try check(uncertain.cursor == 0 && uncertain.pending?.attempted == true)
    try await rejects { try uncertain.discard(confirmedCursor: 0) }
    try await rejects {
      try await uncertain.upload(now: now, persist: { _ in }, send: { _, _ in (200, 1) })
    }
    try await uncertain.upload(
      now: now.addingTimeInterval(31), persist: { _ in },
      send: { _, _ in
        (200, 9)
      })
    try check(uncertain.cursor == 0 && uncertain.pending?.body == body)
    try await uncertain.upload(
      now: now.addingTimeInterval(65), persist: { durable = try cipher.seal($0) },
      send: {
        request, _ in (200, request == body ? 1 : nil)
      })
    var synced = try cipher.open(durable)
    try check(synced.cursor == 1 && synced.pending == nil)
    try synced.enqueue(rows, now: now)
    try check(synced.pending == nil)
    rows[0].values = ["busy_seconds": 0, "meetings": 0]
    try synced.enqueue(rows, now: now)
    let next = try JSONDecoder().decode(Batch.self, from: synced.pending!.body)
    try check(next.cursor == 1 && next.aggregates.count == 1 && next.aggregates[0].revision == 2)
    for status in [400, 401, 403, 409] {
      var rejected = synced
      try await rejected.upload(
        now: now, persist: { durable = try cipher.seal($0) },
        send: { _, _ in
          (status, nil)
        })
      var restored = try cipher.open(durable)
      try check(restored.pending?.rejection == status && restored.cursor == 1)
      try await rejects { try restored.checkAccess(now: now) }
      try await rejects { try restored.discard(confirmedCursor: 2) }
      if status == 400 {
        try restored.discard(confirmedCursor: 1)
        try check(restored.pending == nil)
      } else {
        try await rejects { try restored.discard(confirmedCursor: 1) }
      }
    }
    try await rejects { try state.checkAccess(now: state.expires) }
  }

  private static func queuedRevision() async throws -> Outbox {
    var state = box()
    var rows = [
      DayTotal(day: "2026-03-08", offset: 0, values: ["meetings": 1, "busy_seconds": 1200]),
      DayTotal(day: "2026-03-09", offset: 0, values: ["meetings": 2, "busy_seconds": 3600]),
    ]
    try state.enqueue(rows, now: now)
    try await state.upload(now: now, persist: { _ in }, send: { _, _ in (200, 1) })
    rows[0].values["leave"] = 1
    rows[1].values["workday"] = 1
    try state.enqueue(rows, now: now)
    return state
  }

  static func replayOriginal() async throws {
    var state = try await queuedRevision()
    let cipher = CalendarCipher(token: "synthetic")
    let body = state.pending!.body
    let rows = try JSONDecoder().decode(Batch.self, from: body).aggregates
    let ownerEdit = rows[0]
    let saved = rows[1]
    var durable = Data()
    try await state.upload(
      now: now, persist: { durable = try cipher.seal($0) }, send: { _, _ in (404, nil) })
    state = try cipher.open(durable)
    try check(state.pending?.body == body && state.pending?.rejection == nil)
    try await rejects {
      try await state.upload(now: now, persist: { _ in }, send: { _, _ in (200, 2) })
    }
    let later = now.addingTimeInterval(31)
    try await state.upload(
      now: later, persist: { _ in }, send: { data, _ in data == body ? (409, nil) : (400, nil) })
    try state.recover(
      confirmedCursor: 2, review: [ownerEdit.day: .hold, saved.day: .hold], now: later)
    let edit = DayTotal(day: saved.day, offset: 60, values: ["meetings": 3, "busy_seconds": 7200])
    try state.enqueue([edit], now: later)
    try state.correct(confirmedCursor: 2, retry: saved.day, now: later)
    let replay = try JSONDecoder().decode(Batch.self, from: state.pending!.body)
    try check(replay.cursor == 2 && replay.aggregates.count == 1)
    let encoder = JSONEncoder()
    encoder.outputFormatting = .sortedKeys
    try check(encoder.encode(replay.aggregates[0]) == encoder.encode(saved))
    try await state.upload(
      now: later, persist: { durable = try cipher.seal($0) }, send: { _, _ in (200, 2) })
    state = try cipher.open(durable)
    try check(state.cursor == 1 && state.held?[saved.day]?.local == edit)
    try await state.upload(
      now: later.addingTimeInterval(31), persist: { durable = try cipher.seal($0) },
      send: { _, _ in (200, 3) })
    state = try cipher.open(durable)
    try check(state.latest[saved.day]?.values == saved.values && state.held?[saved.day] == nil)
    try check(state.pending?.attempted == false && state.held?[ownerEdit.day] != nil)
    let queued = try JSONDecoder().decode(Batch.self, from: state.pending!.body)
    try check(queued.cursor == 3 && queued.aggregates.count == 1)
    let next = queued.aggregates[0]
    try check(
      next.revision == saved.revision + 1 && next.day == saved.day
        && next.offsetMinutes == edit.offset && next.values == edit.values)
  }

  static func conflictRecovery() async throws {
    var state = try await queuedRevision()
    let cipher = CalendarCipher(token: "synthetic")
    let body = state.pending!.body
    let original = try JSONDecoder().decode(Batch.self, from: body)
    let first = original.aggregates[0]
    let second = original.aggregates[1]
    let later = now.addingTimeInterval(31)
    var durable = Data()
    // Both rows committed. The receipt was lost and the owner then replaced the first day.
    var server = Dictionary(
      uniqueKeysWithValues: original.aggregates.map { ($0.day, $0.revision - 1) })
    try await state.upload(
      now: now, persist: { durable = try cipher.seal($0) },
      send: { request, _ in
        guard request == body else { return (400, nil) }
        for row in original.aggregates { server[row.day] = row.revision }
        return (0, nil)
      })
    server[first.day] = first.revision + 1
    var restored = try cipher.open(durable)
    let committed: [String: Outbox.Review] = [first.day: .hold, second.day: .hold]
    let rejected: [String: Outbox.Review] = [first.day: .hold, second.day: .retry]
    try await rejects { try restored.recover(confirmedCursor: 2, review: committed, now: later) }
    try await restored.upload(
      now: later, persist: { durable = try cipher.seal($0) },
      send: { request, _ in
        guard body == request else { return (400, nil) }
        return original.aggregates.allSatisfy { server[$0.day] == $0.revision }
          ? (200, 2) : (409, nil)
      })
    var conflict = try cipher.open(durable)
    try check(conflict.pending?.rejection == 409 && conflict.cursor == 1)
    try await rejects { try conflict.discard(confirmedCursor: 1) }
    try await rejects { try conflict.recover(confirmedCursor: 2, review: [:], now: later) }
    try await rejects {
      try conflict.recover(confirmedCursor: 2, review: [first.day: .hold], now: later)
    }
    try await rejects { try conflict.recover(confirmedCursor: 3, review: committed, now: later) }
    try await rejects { try conflict.recover(confirmedCursor: 0, review: rejected, now: later) }
    try await rejects {
      try conflict.recover(confirmedCursor: 2, review: committed, now: state.expires)
    }
    try await rejects { try conflict.recover(confirmedCursor: 2, review: rejected, now: later) }
    try check(conflict.pending?.body == body && conflict.cursor == 1 && conflict.held == nil)
    try conflict.recover(confirmedCursor: 2, review: committed, now: later)
    var recovered = try cipher.open(cipher.seal(conflict))
    try check(recovered.cursor == 1 && recovered.uploadCursor == 2 && recovered.pending == nil)
    try check(recovered.held?[first.day]?.original.revision == 2)
    try check(recovered.latest[second.day]?.revision == 1)
    var refresh = original.aggregates.map {
      DayTotal(day: $0.day, offset: $0.offsetMinutes, values: $0.values)
    }
    try check(!recovered.enqueue(refresh, now: later))
    refresh[0].values["leave"] = 0
    try check(recovered.enqueue(refresh, now: later))
    recovered = try cipher.open(cipher.seal(recovered))
    try check(recovered.pending == nil && recovered.held?[first.day]?.local == refresh[0])

    // At the selected cursor, a receipt for the original batch cannot acknowledge a new day.
    let another = DayTotal(
      day: "2026-03-10", offset: 0, values: ["meetings": 0, "busy_seconds": 0])
    try check(recovered.enqueue(refresh + [another], now: later))
    let nextBody = recovered.pending!.body
    let wire = try JSONSerialization.jsonObject(with: nextBody) as! NSDictionary
    let expected: [String: Any] = [
      "family": "calendar", "day": another.day, "revision": 1, "offset_minutes": 0,
      "coverage": "complete", "values": another.values,
    ]
    try check(
      wire.isEqual(to: ["account_id": original.accountID, "cursor": 2, "aggregates": [expected]]))
    try await recovered.upload(
      now: later, persist: { durable = try cipher.seal($0) }, send: { _, _ in (200, 2) })
    recovered = try cipher.open(durable)
    try check(recovered.cursor == 1 && recovered.uploadCursor == 2)
    try check(recovered.pending?.body == nextBody && recovered.latest[another.day] == nil)
    try await recovered.upload(
      now: later.addingTimeInterval(31), persist: { durable = try cipher.seal($0) },
      send: { request, _ in request == nextBody ? (200, 3) : (400, nil) })
    recovered = try cipher.open(durable)
    try check(recovered.cursor == 3 && recovered.selectedCursor == nil && recovered.pending == nil)
    try check(!recovered.enqueue(refresh + [another], now: later.addingTimeInterval(32)))
    try check(recovered.held?[first.day]?.local == refresh[0])
    try check(recovered.held?[second.day]?.original.values == second.values)
    try check(recovered.latest[second.day]?.revision == 1)

    // At an unchanged cursor the server rejected the whole batch. Keep the unaffected revision.
    var unchanged = try await queuedRevision()
    try await unchanged.upload(now: now, persist: { _ in }, send: { _, _ in (409, nil) })
    try unchanged.recover(confirmedCursor: 1, review: rejected, now: later)
    let retry = try JSONDecoder().decode(Batch.self, from: unchanged.pending!.body)
    try check(
      retry.cursor == 1 && retry.accountID == original.accountID && retry.aggregates.count == 1)
    let encoder = JSONEncoder()
    encoder.outputFormatting = .sortedKeys
    try check(encoder.encode(retry.aggregates[0]) == encoder.encode(second))
    try check(
      unchanged.pending?.attempted == false && unchanged.held?[first.day]?.original.revision == 2)
    try await unchanged.upload(
      now: later, persist: { durable = try cipher.seal($0) }, send: { _, _ in (200, 2) })
    unchanged = try cipher.open(durable)
    refresh[1].values = second.values
    try check(unchanged.enqueue(refresh, now: later))
    unchanged = try cipher.open(cipher.seal(unchanged))
    try check(
      unchanged.cursor == 2 && unchanged.pending == nil
        && unchanged.latest[second.day]?.revision == 2)
    try check(
      unchanged.held?[first.day]?.local == refresh[0]
        && unchanged.held?[first.day]?.original.values == first.values)
  }

  static func cursorCorrections() async throws {
    let source = try await queuedRevision()
    let binding = CalendarPairing(token: "synthetic", outbox: source)
    let rows = try JSONDecoder().decode(Batch.self, from: source.pending!.body).aggregates
    let held = Dictionary(uniqueKeysWithValues: rows.map { ($0.day, Outbox.Review.hold) })
    let unrelated = DayTotal(
      day: "2026-03-10", offset: 0, values: ["meetings": 0, "busy_seconds": 0])
    let later = now.addingTimeInterval(31)
    for server in [1, 2] {
      let wrong = server == 1 ? 2 : 1
      var box = source
      if server == 2 {
        try await box.upload(now: now, persist: { _ in }, send: { _, _ in (0, nil) })
      }
      try await box.upload(now: later, persist: { _ in }, send: { _, _ in (409, nil) })
      try box.recover(confirmedCursor: wrong, review: held, now: later)
      try check(
        box.cursor == 1 && box.uploadCursor == wrong && box.latest[rows[1].day]?.revision == 1)
      let edited = DayTotal(
        day: rows[0].day, offset: 0, values: ["meetings": 4, "busy_seconds": 5400])
      try box.enqueue([edited, unrelated], now: later)
      try await rejects { try box.correct(confirmedCursor: server, retry: nil, now: later) }
      try await box.upload(now: later, persist: { _ in }, send: { _, _ in (409, nil) })
      try check(box.cursor == 1 && box.pending?.rejection == 409)
      try box.recover(confirmedCursor: wrong, review: [unrelated.day: .hold], now: later)
      box = try binding.open(binding.seal(box))
      try await rejects { try box.correct(confirmedCursor: 3, retry: unrelated.day, now: later) }
      try await rejects { try box.correct(confirmedCursor: 0, retry: nil, now: later) }
      try await rejects { try box.correct(confirmedCursor: server, retry: "unknown", now: later) }
      try box.correct(confirmedCursor: server, retry: nil, now: later)
      try check(box.cursor == 1 && box.pending == nil && box.uploadCursor == server)
      try box.correct(confirmedCursor: server, retry: unrelated.day, now: later)
      box = try binding.open(binding.seal(box))
      let request = try JSONDecoder().decode(Batch.self, from: box.pending!.body)
      try check(request.cursor == server && request.aggregates.count == 1)
      try check(request.aggregates[0].day == unrelated.day && request.aggregates[0].revision == 1)
      for status in [401, 403] {
        var denied = box
        try await denied.upload(now: later, persist: { _ in }, send: { _, _ in (status, nil) })
        denied = try binding.open(binding.seal(denied))
        try await rejects {
          try denied.correct(confirmedCursor: server, retry: unrelated.day, now: later)
        }
        try await rejects {
          try denied.recover(confirmedCursor: server, review: [unrelated.day: .hold], now: later)
        }
        try await rejects {
          try await denied.upload(
            now: later.addingTimeInterval(60), persist: { _ in },
            send: { _, _ in (200, server + 1) })
        }
        try check(denied.cursor == 1 && denied.pending?.rejection == status)
      }
      var accepted = 0
      try await box.upload(
        now: later, persist: { _ in },
        send: { _, _ in
          accepted += 1
          return (200, server + 1)
        })
      box = try binding.open(binding.seal(box))
      try check(!box.enqueue([edited, unrelated], now: later))
      try check(
        accepted == 1 && box.cursor == server + 1 && box.pending == nil && box.selectedCursor == nil
      )
      try check(box.held?[unrelated.day] == nil && box.held?[edited.day]?.local == edited)
      try check(box.held?[edited.day]?.original.values == rows[0].values)
      try check(box.held?[rows[1].day]?.original.revision == 2)
    }
  }

  static func pairingMismatch() async throws {
    let state = box()
    let binding = CalendarPairing(token: "synthetic", outbox: state)
    let data = try binding.seal(state)
    for different in [
      Outbox(origin: origin, account: 9, client: 8, consent: 3, expires: state.expires),
      Outbox(origin: origin, account: 7, client: 9, consent: 3, expires: state.expires),
      Outbox(origin: origin, account: 7, client: 8, consent: 4, expires: state.expires),
      Outbox(origin: origin, account: 7, client: 8, consent: 3, expires: now),
      Outbox(
        origin: URL(string: "https://other.invalid")!, account: 7, client: 8, consent: 3,
        expires: state.expires),
    ] {
      let replacement = CalendarPairing(token: "synthetic", outbox: different)
      try await rejects { _ = try replacement.open(data) }
      try await rejects { _ = try binding.seal(different) }
    }
  }

  static func proxyRetry() async throws {
    let cipher = CalendarCipher(token: "synthetic")
    for code in [405, 421] {
      var state = try await queuedRevision()
      let body = state.pending!.body
      var durable = Data()
      var committed: Data?
      try await state.upload(
        now: now, persist: { durable = try cipher.seal($0) },
        send: { request, _ in
          committed = request
          return (0, nil)
        })
      try check(committed == body)
      try await state.upload(
        now: now.addingTimeInterval(30), persist: { durable = try cipher.seal($0) },
        send: { request, _ in request == committed ? (code, nil) : (409, nil) })
      var restored = try cipher.open(durable)
      try check(restored.pending?.body == body && restored.cursor == 1)
      try await rejects { try restored.discard(confirmedCursor: 1) }
      try await rejects { try restored.discard(confirmedCursor: 2) }
      try await rejects {
        try await restored.upload(
          now: now.addingTimeInterval(59), persist: { _ in }, send: { _, _ in (200, 2) })
      }
      try await restored.upload(
        now: now.addingTimeInterval(60), persist: { _ in },
        send: { request, _ in request == committed ? (200, 2) : (409, nil) })
      try check(restored.cursor == 2 && restored.pending == nil)
    }
  }

  static func clockRollback() async throws {
    var state = try await queuedRevision()
    let body = state.pending!.body
    let cipher = CalendarCipher(token: "synthetic")
    var durable = Data()
    try await state.upload(
      now: now, persist: { durable = try cipher.seal($0) }, send: { _, _ in (0, nil) })
    let corrected = now.addingTimeInterval(-7 * 86400)
    var restored = try cipher.open(durable)
    try await restored.upload(
      now: corrected, persist: { durable = try cipher.seal($0) },
      send: { request, _ in request == body ? (503, nil) : (409, nil) })
    var retry = try cipher.open(durable)
    try check(retry.pending?.body == body && retry.cursor == 1)
    for delay in [0.0, 29.0] {
      try await rejects {
        try await retry.upload(
          now: corrected.addingTimeInterval(delay), persist: { _ in }, send: { _, _ in (200, 2) })
      }
    }
    try await retry.upload(
      now: corrected.addingTimeInterval(30), persist: { _ in },
      send: { request, _ in request == body ? (200, 2) : (409, nil) })
    try check(retry.cursor == 2 && retry.pending == nil)
  }

  static func timeoutRecovery() async throws {
    var state = try await queuedRevision()
    let body = state.pending!.body
    let cipher = CalendarCipher(token: "synthetic")
    var durable = Data()
    try await state.upload(
      now: now, persist: { durable = try cipher.seal($0) }, send: { _, _ in (408, 2) })
    var restored = try cipher.open(durable)
    try check(
      restored.pending?.rejection == nil && restored.pending?.body == body && restored.cursor == 1)
    try await rejects { try restored.recover(confirmedCursor: 2, review: [:], now: now) }
    try await rejects {
      try await restored.upload(
        now: now.addingTimeInterval(29), persist: { _ in }, send: { _, _ in (200, 2) })
    }
    let later = now.addingTimeInterval(31)
    for code in [401, 403] {
      var denied = restored
      try await denied.upload(now: later, persist: { _ in }, send: { _, _ in (code, nil) })
      try await rejects { _ = try denied.recoveryRows(confirmedCursor: 2, now: later) }
      try await rejects { try denied.discard(confirmedCursor: 1) }
      try check(
        denied.cursor == 1 && denied.pending?.body == body && denied.pending?.rejection == code)
    }
    try await restored.upload(
      now: later, persist: { _ in },
      send: { request, _ in
        request == body ? (200, 2) : (400, nil)
      })
    try check(restored.cursor == 2 && restored.pending == nil)
  }
}
