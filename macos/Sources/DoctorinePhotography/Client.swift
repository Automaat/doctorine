import Darwin
import DoctorineSync
import Foundation

@main
struct Client {
  static let device = KeychainItem<DeviceKey>(name: "device")
  static let state = KeychainItem<PhotographyQueue>(name: "queue")

  static func main() async {
    do {
      guard isatty(STDIN_FILENO) == 1, isatty(STDOUT_FILENO) == 1 else {
        throw PhotographyError.unavailable
      }
      // Serialize receipt updates and local disconnect across processes.
      let lock = FileManager.default.homeDirectoryForCurrentUser
        .appendingPathComponent(".doctorine-photography.lock")
      let fd = open(lock.path, O_CREAT | O_RDWR | O_NOFOLLOW | O_EXLOCK | O_NONBLOCK, 0o600)
      guard fd >= 0 else { throw PhotographyError.busy }
      defer { close(fd) }
      try await run()
    } catch {
      print("Stopped. Check the command, pairing, Keychain access and any pending day.")
      exit(1)
    }
  }

  static func ask(_ prompt: String) throws -> String {
    print(prompt)
    guard let line = readLine(), !line.isEmpty else { throw PhotographyError.unavailable }
    return line
  }

  static func number(_ prompt: String) throws -> Int {
    guard let number = Int32(try ask(prompt)), number > 0 else {
      throw PhotographyError.unavailable
    }
    return Int(number)
  }

  static func pair() throws {
    guard try device.read() == nil, try state.read() == nil,
      let origin = Upload.origin(try ask("Trusted Doctorine HTTPS origin"))
    else { throw PhotographyError.unavailable }
    let queue = try PhotographyQueue(
      origin: origin, account: number("Account number"),
      client: number("Fresh photography-only client number"),
      consentRevision: number("Approved photography consent revision"), binding: UUID())
    var buffer = [CChar](repeating: 0, count: 128)
    defer {
      _ = buffer.withUnsafeMutableBytes { $0.initializeMemory(as: UInt8.self, repeating: 0) }
    }
    guard readpassphrase("Device key (hidden) ", &buffer, buffer.count, RPP_REQUIRE_TTY) != nil,
      let token = buffer.withUnsafeBufferPointer({
        $0.baseAddress.flatMap(String.init(validatingCString:))
      }),
      Upload.isDeviceKey(token)
    else { throw PhotographyError.unavailable }
    try device.save(DeviceKey(binding: queue.binding, token: token), create: true)
    try state.save(queue, create: true)
    print("Saved locally. Doctorine checks access on upload.")
  }

  static func reconcile(_ stored: PhotographyQueue, retry: Bool) throws {
    var queue = stored
    var day: String?
    if retry {
      guard !queue.paused, queue.pending == nil else { throw PhotographyError.busy }
      let choice = try ask("Enter the exact held day verified absent in Doctorine (YYYY-MM-DD)")
      guard let held = queue.conflicts?[choice], held.canRetry else {
        throw PhotographyError.unavailable
      }
      day = choice
      print(String(decoding: held.original, as: UTF8.self))
    } else {
      guard queue.pauseStatus == 409 || queue.canCorrectCursor else {
        throw PhotographyError.unavailable
      }
      if let pending = queue.pending { print(String(decoding: pending, as: UTF8.self)) }
    }
    print("Review saved days and refresh Settings → Device sync at the displayed origin.")
    let account = try number("Confirmed account number")
    let client = try number("Confirmed active client number")
    let revision = try number("Current photography consent revision")
    guard let cursor = Int(try ask("Confirmed client cursor in Settings")) else {
      throw PhotographyError.unavailable
    }
    let prompt =
      retry
      ? "If access is active and this day was never saved, type RETRY to queue only this day."
      : "If access is active, type RECONCILE to select this cursor and keep rejected days local."
    guard try ask(prompt) == (retry ? "RETRY" : "RECONCILE") else { return }
    guard let key = try device.read() else { throw PhotographyError.unavailable }
    try queue.reconcile(
      binding: key.binding, account: account, client: client, consentRevision: revision,
      confirmedCursor: cursor, retry: day)
    try state.save(queue)
    if let day { print("Queued \(day) for review with send.") }
    print("Selected cursor \(queue.uploadCursor). Last receipt \(queue.cursor). Nothing sent.")
  }

  static func showConflicts(_ queue: PhotographyQueue) {
    let conflicts = queue.conflicts ?? [:]
    if conflicts.isEmpty { print("No locally held conflicts.") }
    for (day, conflict) in conflicts.sorted(by: { $0.key < $1.key }) {
      print("Held day \(day) · Original batch")
      print(String(decoding: conflict.original, as: UTF8.self))
      if conflict.canRetry && !queue.paused && queue.pending == nil {
        print("If this day was never saved, verify its cursor and use retry.")
      }
      for edit in conflict.edits {
        print("Local edit · Offset \(edit.offset) min · \(edit.values)")
      }
    }
  }

  static func explainPause(_ queue: PhotographyQueue) {
    switch queue.pauseStatus {
    case 409: print("Conflict. Check the saved day and cursor, then use reconcile.")
    case 401, 403: print("Access denied. Stop and review in Doctorine. Fresh pairing required.")
    default: print("Request rejected. Check the grant and batch in Doctorine before clearing.")
    }
  }

  static func run() async throws {
    guard CommandLine.arguments.count == 2 else { throw PhotographyError.unavailable }
    let command = CommandLine.arguments[1]
    if command == "clear" {
      if try ask(
        "Check any uncertain receipt first. Type CLEAR to erase key, queue and held edits.")
        == "CLEAR"
      {
        try device.remove()
        try state.remove()
        print("Local data removed. Revoke the client in Doctorine.")
      }
      return
    }
    if command == "pair" { return try pair() }
    guard var queue = try state.read() else { throw PhotographyError.unavailable }
    print(
      "Account \(queue.account) · Client \(queue.client) · \(queue.origin) · Consent \(queue.consentRevision) · Last receipt \(queue.cursor) · Upload cursor \(queue.uploadCursor)"
    )
    if command == "conflicts" { return showConflicts(queue) }
    if command == "reconcile" || command == "retry" {
      return try reconcile(queue, retry: command == "retry")
    }
    if queue.paused { return explainPause(queue) }
    if command == "queue" {
      let row = try Photography(ask("Enter one LRC1 row"))
      try queue.enqueue(row)
      print("Partial day \(row.day) · Offset \(row.offset) min · \(row.values)")
      let held = queue.conflicts?[row.day] != nil
      if held {
        print("This day has a conflict. The edit will stay local only.")
      } else if queue.pending == nil {
        print("Unchanged since the last receipt. Nothing queued.")
        return
      } else if let previous = queue.accepted?[row.day] {
        print("This replaces the entire day. Last accepted totals: \(previous.values)")
      }
      if try ask("Type SAVE to keep this day offline") == "SAVE" {
        try state.save(queue)
        print(held ? "Local edit saved. Nothing queued for this day." : "Queued. Nothing sent.")
      }
      return
    }
    guard command == "send" else { throw PhotographyError.unavailable }
    guard let pending = queue.pending else {
      print("Nothing queued.")
      return
    }
    print(String(decoding: pending, as: UTF8.self))
    if queue.attempted { print("Receipt uncertain. Retry only with the same grant.") }
    guard try ask("Check account and access. Type SEND to upload this exact batch.") == "SEND"
    else { return }
    guard let key = try device.read() else { throw PhotographyError.unavailable }
    let body = try queue.prepare(binding: key.binding)
    try state.save(queue)
    let result = await Upload.send(body, origin: queue.origin, token: key.token)
    queue.receive(status: result.status, receipt: result.receipt)
    try state.save(queue)
    if queue.pending == nil {
      print("Accepted. Cursor \(queue.cursor).")
    } else if queue.paused {
      explainPause(queue)
    } else {
      print("Receipt uncertain. Wait before retrying this same batch.")
    }
  }
}
