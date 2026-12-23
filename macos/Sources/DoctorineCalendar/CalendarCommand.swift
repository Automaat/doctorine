import AppKit
import Darwin
import DoctorineSync
import Foundation

@main
struct CalendarCommand {
  static func main() async {
    do {
      guard CommandLine.arguments.count == 2, isatty(STDIN_FILENO) == 1, isatty(STDOUT_FILENO) == 1
      else {
        print(
          "Run DoctorineCalendar pair | preview | status | upload | recover | correct | discard | erase in a private terminal."
        )
        exit(1)
      }
      try await run(CommandLine.arguments[1])
    } catch CalendarFailure.cancelled {
      print("Cancelled.")
    } catch {
      // Provider and transport errors can include event data, file paths or URLs.
      print(
        "Stopped. Check access, calendar selection, device status and the local queue before retrying."
      )
      exit(1)
    }
  }

  private static func input(_ prompt: String) throws -> String {
    print(prompt)
    guard let value = readLine() else { throw CalendarFailure.cancelled }
    return value
  }

  private static func hidden(_ prompt: String) throws -> String {
    var buffer = [CChar](repeating: 0, count: 4096)
    guard readpassphrase(prompt, &buffer, buffer.count, RPP_REQUIRE_TTY) != nil else {
      throw CalendarFailure.cancelled
    }
    return String(decoding: buffer.prefix { $0 != 0 }.map { UInt8(bitPattern: $0) }, as: UTF8.self)
  }

  private static func confirm(_ prompt: String) throws {
    guard try input(prompt + " Type yes to continue.") == "yes" else {
      throw CalendarFailure.cancelled
    }
  }

  private static func pair(_ store: CalendarStore) throws {
    try confirm("Use a new calendar-only client with cursor zero from Settings → Device sync.")
    guard let origin = try Upload.origin(hidden("Trusted Doctorine HTTPS origin: ")),
      let account = try Int(input("Account number:")), account > 0,
      let id = try Int(input("Client number:")), id > 0,
      let grant = try Int(input("Calendar consent revision:")), grant > 0,
      let expires = try ISO8601DateFormatter().date(
        from: input("Expiry (UTC, YYYY-MM-DDTHH:MM:SSZ):")),
      expires > Date(), expires.timeIntervalSinceNow <= 30 * 86400
    else {
      throw CalendarFailure.invalidSelection
    }
    let outbox = Outbox(
      origin: origin, account: account, client: id, consent: grant, expires: expires)
    try store.pair(outbox, token: hidden("One-time calendar device key: "))
    print("Saved locally. No Google access or upload started.")
  }

  private static func collect() async throws -> [DayTotal] {
    let path = try hidden("Local Desktop OAuth JSON path: ")
    let client = try JSONDecoder().decode(
      DesktopClient.self, from: Data(contentsOf: URL(fileURLWithPath: path)))
    let window = try Window(
      from: input("From (YYYY-MM-DD):"), through: input("Through (YYYY-MM-DD):"), zone: .current)
    var calendars: [String] = []
    while calendars.count < 10 {
      let id = try hidden("Calendar ID or primary (blank to finish): ")
      if id.isEmpty { break }
      calendars.append(id)
    }
    guard !calendars.isEmpty else { throw CalendarFailure.invalidSelection }
    try confirm(
      "Read selected Google calendars in the current Mac time zone? Cancel with Control-C.")
    let (auth, code) = try await Loopback.signIn(client: client.installed) { url in
      guard NSWorkspace.shared.open(url) else { throw CalendarFailure.unavailable }
    }
    let access = try await auth.exchange(code: code, send: GoogleCalendar.send)
    return try await GoogleCalendar.preview(
      token: access, calendars: calendars, window: window, send: GoogleCalendar.send)
  }

  private static func review(_ rows: [DayTotal], box: Outbox) throws
    -> [DayTotal]
  {
    try rows.map { row in
      var result = row
      print(
        "\(row.day) · \(row.values["meetings"]!) meetings · \(row.values["busy_seconds"]!) busy seconds"
      )
      let held = box.held?[row.day]
      if held != nil { print("Held day. Changes stay on this Mac for owner review.") }
      let previous = held?.local.values ?? box.latest[row.day]?.values
      for flag in ["leave", "workday"] {
        let old = previous?[flag]
        let label = old.map(String.init) ?? "unknown"
        switch try input("\(flag) (0 no, 1 yes, ? unknown, return keeps \(label)):") {
        case "0": result.values[flag] = 0
        case "1": result.values[flag] = 1
        case "?": result.values[flag] = nil
        case "": result.values[flag] = old
        default: throw CalendarFailure.invalidSelection
        }
      }
      return result
    }
  }

  private static func status(_ box: Outbox) throws {
    print(
      "Account \(box.account) · Client \(box.client) · Consent \(box.consent) · Last receipt \(box.cursor) · Upload cursor \(box.uploadCursor)"
    )
    if let held = box.held {
      for (day, conflict) in held.sorted(by: { $0.key < $1.key }) {
        print(
          "Held for owner review: \(day) · original revision \(conflict.original.revision) · offset \(conflict.original.offsetMinutes) · \(conflict.original.values)"
        )
        print("Local only · offset \(conflict.local.offset) · \(conflict.local.values)")
      }
    }
    guard let pending = box.pending else {
      print("No pending upload.")
      return
    }
    if let status = pending.rejection {
      print("Paused after HTTP \(status). Reconcile in Doctorine.")
      if status == 409 { print("Use recover after reviewing the cursor and every day.") }
    } else {
      print(
        pending.attempted ? "Unconfirmed. Wait 30 seconds before exact retry." : "Queued locally.")
    }
    for row in try JSONDecoder().decode(Batch.self, from: pending.body).aggregates {
      print("\(row.day) · offset \(row.offsetMinutes) · revision \(row.revision) · \(row.values)")
    }
  }

  private static func recover(_ box: inout Outbox) throws {
    guard box.pending?.rejection == 409 else { throw CalendarFailure.conflict }
    try confirm("Have you verified the original active account, client and consent in Settings?")
    guard let cursor = try Int(input("Current server cursor for that client:")) else {
      throw CalendarFailure.cancelled
    }
    let rows = try box.recoveryRows(confirmedCursor: cursor, now: Date())
    let changed = cursor != box.uploadCursor
    if changed { print("Cursor changed. Hold every day before reviewing individual retries.") }
    var review: [String: Outbox.Review] = [:]
    for row in rows {
      let action = changed ? "" : "retry for a verified missing day, "
      print("\(row.day) · revision \(row.revision) · offset \(row.offsetMinutes) · \(row.values)")
      let answer = try input(
        "Compare with Doctorine. Enter \(action)hold to set aside, or return to cancel:")
      guard let decision = Outbox.Review(rawValue: answer) else { throw CalendarFailure.cancelled }
      review[row.day] = decision
    }
    try confirm("Apply this review? Held dates stay local until an explicit retry.")
    try box.recover(confirmedCursor: cursor, review: review, now: Date())
  }

  static func run(_ action: String) async throws {
    let store = try CalendarStore()
    defer { withExtendedLifetime(store) {} }
    switch action {
    case "pair": return try pair(store)
    case "erase":
      try confirm(
        "Remove the local key, history and queue? Revoke the client separately in Doctorine.")
      return try store.erase()
    default: break
    }
    var (box, pairing) = try store.load()
    try status(box)
    switch action {
    case "status": return
    case "preview":
      try box.checkAccess(now: Date())
      guard box.pending == nil else { throw CalendarFailure.conflict }
      try confirm("Confirm the account, client and consent above are still active.")
      let rows = try await collect()
      let preview = try review(rows, box: box)
      guard try box.enqueue(preview, now: Date()) else {
        print("No changes.")
        return
      }
      try status(box)
      try confirm("Save these changes locally? Held days stay out of uploads.")
      try store.save(box, pairing: pairing)
    case "upload":
      guard box.pending != nil else { return }
      try box.checkAccess(now: Date())
      try confirm("Send only these totals using the original active account, client and consent?")
      try await box.upload(
        now: Date(), persist: { try store.save($0, pairing: pairing) },
        send: {
          body, origin in
          await Upload.send(body, origin: origin, token: pairing.token)
        })
      try status(box)
      if box.pending?.attempted == true { throw CalendarFailure.unavailable }
      if box.pending != nil {
        print("Original acknowledged. Review the queued local edit before uploading it separately.")
      }
    case "recover":
      try recover(&box)
      try store.save(box, pairing: pairing)
      try status(box)
    case "correct":
      guard box.pending == nil else { throw CalendarFailure.conflict }
      try confirm(
        "Verify the original account, active client, consent and current cursor in Settings.")
      guard let cursor = try Int(input("Current server cursor for that client:")) else {
        throw CalendarFailure.cancelled
      }
      let day = try input(
        "Enter a held date (YYYY-MM-DD) to replay its original values, or return to change only the upload cursor:"
      )
      try box.correct(confirmedCursor: cursor, retry: day.isEmpty ? nil : day, now: Date())
      try status(box)
      try confirm("Save this selection locally? No receipt will be recorded.")
      try store.save(box, pairing: pairing)
    case "discard":
      try confirm("Discard the pending batch after checking its status in Doctorine?")
      let cursor = try box.pending?.attempted == true ? Int(input("Confirmed client cursor:")) : nil
      try box.discard(confirmedCursor: cursor)
      try store.save(box, pairing: pairing)
    default: throw CalendarFailure.invalidSelection
    }
  }
}
