import DoctorineSync
import Foundation

@main
struct DoctorineMovies {
  static func main() async {
    do {
      try await run(Array(CommandLine.arguments.dropFirst()))
    } catch {
      switch error {
      case MovieError.settings:
        print("Check settings. Use a fresh movies-only device key and two trusted HTTPS origins.")
      case MovieError.access, MovieError.paused:
        print("Access denied or pairing changed. Stop, revoke and remove before pairing again.")
      case MovieError.busy:
        print("Stop the other movie client command first.")
      case MovieError.conflict:
        print("Check preview and the client cursor in Doctorine before quarantine or review.")
      case MovieError.rejected:
        print("Request rejected. Check the account and request format. Cursor unchanged.")
      case MovieError.offline:
        print("No confirmed receipt. Wait a minute before retrying sync.")
      case MovieError.unavailable:
        print("Playback unavailable. Observation stopped.")
      default:
        print("Protected storage unavailable. Stop and check Keychain.")
      }
      exit(1)
    }
  }

  private static func prompt(_ label: String) throws -> String {
    var bytes = [CChar](repeating: 0, count: 1024)
    guard readpassphrase(label + " (hidden): ", &bytes, bytes.count, RPP_REQUIRE_TTY) != nil
    else { throw MovieError.settings }
    return String(decoding: bytes.prefix { $0 != 0 }.map { UInt8(bitPattern: $0) }, as: UTF8.self)
  }

  private static func pair() async throws {
    guard try Storage.load("pairing", as: Pairing.self) == nil,
      try Storage.load("queue", as: Queue.self) == nil
    else { throw MovieError.paused }
    let config = try Configuration(
      doctorine: prompt("Doctorine HTTPS origin"), key: prompt("Movies-only device key"),
      account: Int(prompt("Account number")) ?? 0, client: Int(prompt("Client number")) ?? 0,
      consent: Int(prompt("Movies consent revision")) ?? 0,
      jellyfin: prompt("Jellyfin HTTPS origin"), token: prompt("Jellyfin user token"))
    let owner = try await Jellyfin(config: config).owner()
    let pairing = Pairing(id: UUID(), config: config, owner: owner)
    try Storage.create("queue", Queue(pairing))
    try Storage.create("pairing", pairing)
    print("Paired locally. Observation and uploads are off.")
  }

  static func observe(
    _ pairing: Pairing, queue: inout Queue, provider: Jellyfin,
    now: () -> Date, save: (Queue) throws -> Void, wait: () async throws -> Void
  ) async throws {
    try queue.check(pairing)
    var observation = Observation(zone: .current)
    while !Task.isCancelled {
      do {
        let rows = try await provider.snapshot(owner: pairing.owner)
        let before = queue.days
        try observation.record(rows, at: now(), into: &queue.days)
        if before != queue.days { try save(queue) }
      } catch MovieError.access {
        queue.paused = true
        try save(queue)
        throw MovieError.access
      }
      try await wait()
    }
  }

  private static func run(_ args: [String]) async throws {
    guard args.count == 1, let operation = args.first,
      ["pair", "observe", "preview", "sync", "quarantine", "review", "remove"].contains(operation)
    else {
      print("DoctorineMovies pair | observe | preview | sync | quarantine | review | remove")
      exit(2)
    }
    let lock = try Storage.lock()
    defer { close(lock) }
    if operation == "remove" {
      try Storage.remove()
      print("Removed local pairing and totals. Revoke both credentials at their sources.")
      return
    }
    if operation == "pair" { return try await pair() }
    guard var queue = try Storage.load("queue", as: Queue.self) else { throw MovieError.settings }
    if operation == "preview" {
      print(try queue.preview())
      return
    }
    guard let pairing = try Storage.load("pairing", as: Pairing.self) else {
      throw MovieError.paused
    }
    try queue.check(pairing)
    switch operation {
    case "observe":
      print("Observing locally. Press Control-C to stop before preview or sync.")
      try await observe(
        pairing, queue: &queue, provider: Jellyfin(config: pairing.config),
        now: Date.init, save: Storage.save
      ) {
        try await Task.sleep(for: .seconds(10))
      }
    case "sync":
      let sent = try await queue.sync(pairing, now: Date(), save: Storage.save, send: Upload.send)
      print(sent ? "One day acknowledged. Preview remaining totals." : "No new totals ready.")
    default:
      guard let cursor = try Int(prompt("Confirmed Doctorine cursor")) else {
        throw MovieError.conflict
      }
      if operation == "review" {
        let day = try prompt("Held day to retry (YYYY-MM-DD), or Return for cursor only")
        try queue.review(confirmedCursor: cursor, retry: day.isEmpty ? nil : day) { item in
          print("Selected day \(item.day) · cursor \(cursor) · partial coverage")
          return try prompt("Type RETRY only if this day was never saved in Doctorine") == "RETRY"
        }
      } else {
        try queue.quarantine(confirmedCursor: cursor)
      }
      try Storage.save(queue)
      print("Selection saved locally. Check preview before running sync.")
    }
  }
}
