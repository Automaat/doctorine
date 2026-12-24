import DoctorineSync
import Foundation

@main
struct MusicCommand {
  static func main() async {
    do {
      try await run(Array(CommandLine.arguments.dropFirst()))
    } catch {
      switch error {
      case MusicError.unavailable:
        print("No supported observations or pending upload. Check input and permissions.")
      case MusicError.pending: print("Resolve the pending upload first.")
      case MusicError.retry:
        print("Receipt missing. Retry send after a minute with the same pairing.")
      case MusicError.paused: print("Queue paused. Review the client and day in Doctorine.")
      case MusicError.cancelled: print("Cancelled.")
      default:
        print("Check arguments, export format, pairing and unlocked storage. No automatic retry.")
      }
      exit(1)
    }
  }

  static func positive(_ text: String) throws -> Int {
    guard let value = Int(text), value > 0 else { throw MusicError.invalid }
    return value
  }

  static func confirm(_ prompt: String) throws {
    print("\(prompt) Type YES to confirm.")
    guard readLine() == "YES" else { throw MusicError.cancelled }
  }

  static func history(_ paths: ArraySlice<String>) throws -> [MusicDay] {
    var listening = Listening()
    for path in paths { try listening.read(Data(contentsOf: URL(fileURLWithPath: path))) }
    return try listening.preview()
  }

  static func show(_ total: MusicDay) {
    let values = total.values.sorted(by: { $0.key < $1.key }).map { "\($0.key)=\($0.value)" }
    print(
      "\(total.day) UTC offset \(total.offset) min · partial · \(values.joined(separator: " "))")
  }

  static func show(_ item: Batch.Aggregate) {
    show(MusicDay(day: item.day, offset: item.offsetMinutes, values: item.values))
  }

  static func recover(
    _ queue: inout MusicQueue, serverCursor: Int,
    review: (String) throws -> Void = confirm
  ) throws {
    let local = queue.cursor
    try queue.recover(serverCursor: serverCursor) { item in
      show(item)
      try review(
        """
        Have you checked this client's cursor \(serverCursor) in Settings and reviewed \
        \(item.day) and its latest revision in Doctorine?
        Select upload cursor \(serverCursor). Last receipt stays at \(local). \
        The original send may have committed. Hold revision \(item.revision) and later \
        changes locally without acknowledging or resending them. Resume other days?
        """)
    }
  }

  static func review(
    _ queue: inout MusicQueue, serverCursor: Int, retry day: String?,
    confirmChoice: (String) throws -> Void = confirm
  ) throws {
    let local = queue.cursor
    try queue.review(serverCursor: serverCursor, retry: day) { item in
      let action: String
      if let item {
        show(item)
        action = """
          Confirm \(item.day) revision \(item.revision) was rejected only because of the \
          selected cursor and this day has no saved or withdrawn record in Doctorine. \
          Queue only this unchanged day for a separate send?
          """
      } else {
        action = "Keep all held days local and change only the upload cursor?"
      }
      try confirmChoice(
        """
        Have you verified this client's active grant and cursor \(serverCursor) in Settings?
        Last receipt stays at \(local). \(action)
        """)
    }
  }

  static func run(_ args: [String]) async throws {
    guard let command = args.first else { throw MusicError.invalid }
    if command == "preview" {
      try history(args.dropFirst()).forEach(show)
      return
    }
    let directory = URL.applicationSupportDirectory.appendingPathComponent("DoctorineMusic")
    let storage = try Storage(directory: directory)
    defer { withExtendedLifetime(storage) {} }
    switch command {
    case "pair" where args.count == 5:
      guard let origin = Upload.origin(args[1]) else { throw MusicError.invalid }
      let grant = try Grant(
        origin: origin, account: positive(args[2]), client: positive(args[3]),
        consent: positive(args[4]))
      var buffer = [CChar](repeating: 0, count: 256)
      let entry = buffer.withUnsafeMutableBufferPointer { bytes in
        readpassphrase("Music-only device key: ", bytes.baseAddress, bytes.count, RPP_REQUIRE_TTY)
          .flatMap { String(validatingCString: $0) }
      }
      guard let token = entry, Upload.isDeviceKey(token) else {
        throw MusicError.invalid
      }
      try storage.pair(Credential(grant: grant, token: token))
      print("Paired locally. Nothing sent.")
      return
    case "forget" where args.count == 1:
      try confirm(
        "Delete the local music key, queue, held conflicts and saved totals? Revoke separately in Settings."
      )
      try storage.forget()
      return
    default: break
    }

    guard args.count >= 3 else { throw MusicError.invalid }
    let (stored, credential) = try storage.read()
    var queue = stored
    let grant = credential.grant
    guard try positive(args[1]) == grant.account, try positive(args[2]) == grant.client else {
      throw MusicError.unpaired
    }
    switch command {
    case "status" where args.count == 3:
      print("Last receipt \(queue.cursor), consent revision \(grant.consent).")
      if let position = queue.selectedCursor { print("Selected upload cursor \(position).") }
      if let body = queue.pending {
        let batch = try JSONDecoder().decode(Batch.self, from: body)
        for item in batch.aggregates {
          print("Pending revision \(item.revision)")
          show(item)
        }
      } else {
        print("Nothing pending.")
      }
      if let status = queue.stopped { print("Stopped (\(status)).") }
      for (_, conflict) in queue.conflicts.sorted(by: { $0.key < $1.key }) {
        let batch = try JSONDecoder().decode(Batch.self, from: conflict.request)
        for item in batch.aggregates {
          print("Held conflict at cursor \(batch.cursor), revision \(item.revision).")
          show(item)
        }
        for total in conflict.later {
          print("Later local change, not queued for upload.")
          show(total)
        }
      }
    case "import" where args.count >= 5, "observe" where args.count == 4:
      guard queue.stopped == nil else { throw MusicError.paused }
      guard queue.pending == nil else { throw MusicError.pending }
      let total: MusicDay
      if command == "observe" {
        try confirm("Read subscription playback while Music is running for this session?")
        let days = try await Playback.observe(seconds: positive(args[3])).preview()
        days.forEach(show)
        print("Choose one day (YYYY-MM-DD) to queue. Other observations will be discarded.")
        let day = readLine()
        guard let selected = days.first(where: { $0.day == day }) else {
          throw MusicError.cancelled
        }
        total = selected
      } else {
        guard let selected = try history(args.dropFirst(4)).first(where: { $0.day == args[3] })
        else { throw MusicError.unavailable }
        total = selected
      }
      if queue.conflicts[total.day] != nil {
        show(total)
        try confirm("This day has a conflict. Keep this change locally for owner review only?")
        try queue.enqueue(total)
        try storage.save(queue)
        print("Held locally. Nothing queued for upload.")
        return
      }
      if let previous = queue.previous(total.day) {
        guard previous != total else {
          print("Already sent.")
          return
        }
        print("Last sent, to be replaced in full:")
        show(previous)
      }
      show(total)
      try confirm("Queue this whole day for the paired account? Missing fields are unknown.")
      try queue.enqueue(total)
      try storage.save(queue)
      print("Queued offline.")
    case "send" where args.count == 3:
      let body = try queue.next(for: grant)
      let response = await Upload.send(body, origin: grant.origin, token: credential.token)
      try queue.receive(status: response.status, receipt: response.receipt)
      try storage.save(queue)
      if let status = queue.stopped {
        print("Upload stopped (\(status)).")
        throw MusicError.paused
      }
      guard queue.pending == nil else { throw MusicError.retry }
      print("Accepted.")
    case "recover" where args.count == 4:
      guard let cursor = Int(args[3]) else { throw MusicError.invalid }
      try recover(&queue, serverCursor: cursor)
      try storage.save(queue)
      print("Conflict held for owner review. Other days can now be queued.")
    case "review" where args.count == 4 || args.count == 5:
      guard let cursor = Int(args[3]) else { throw MusicError.invalid }
      try review(&queue, serverCursor: cursor, retry: args.count == 5 ? args[4] : nil)
      try storage.save(queue)
      print(queue.pending == nil ? "Upload cursor selected." : "One day queued. Use send to retry.")
    default: throw MusicError.invalid
    }
  }
}
