import Darwin
import Foundation

enum QuickMetric: String, Codable, CaseIterable {
  case energy, sleepiness
}

enum QuickError: Error {
  case unavailable, expired, quiet, invalid, full
}

struct QuickAccess: Codable, Equatable {
  let generation: UUID
  let quietStart: Int
  let quietEnd: Int

  init(quietStart: Int, quietEnd: Int) {
    self.generation = UUID()
    self.quietStart = quietStart
    self.quietEnd = quietEnd
  }

  func allows(_ date: Date, zone: TimeZone) -> Bool {
    guard (0..<24).contains(quietStart), (0..<24).contains(quietEnd), quietStart != quietEnd
    else { return false }
    var calendar = Calendar(identifier: .gregorian)
    calendar.timeZone = zone
    let hour = calendar.component(.hour, from: date)
    return quietStart < quietEnd
      ? hour < quietStart || hour >= quietEnd
      : hour >= quietEnd && hour < quietStart
  }
}

struct QuickRating: Codable, Equatable {
  let id: UUID
  let metric: QuickMetric
  let score: Int
  let date: Date
  let offset: Int
}

struct QuickReminder: Codable {
  let id: UUID
  let metric: QuickMetric
  let date: Date

  var expires: Date { date.addingTimeInterval(900) }

  func canRespond(at now: Date) -> Bool { date <= now && now < expires }
}

// The inbox holds quick capture settings and pending actions, never journal history.
struct QuickInbox {
  private struct State: Codable {
    let access: QuickAccess
    var widget = UUID()
    var reminder: QuickReminder?
    var pending: [QuickRating] = []
    var importing: UUID?
  }

  let directory: URL
  private var file: URL { directory.appendingPathComponent("inbox.json") }

  static func shared() throws -> Self {
    guard
      let group = FileManager.default.containerURL(
        forSecurityApplicationGroupIdentifier: "group.com.automaat.Doctorine.quick")
    else { throw QuickError.unavailable }
    return Self(directory: group.appendingPathComponent("QuickCapture", isDirectory: true))
  }

  // Lock the stable directory inode, since atomic replacement changes the file inode.
  private func locked<T>(_ action: () throws -> T) throws -> T {
    var folder = directory
    try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
    var flags = URLResourceValues()
    flags.isExcludedFromBackup = true
    try folder.setResourceValues(flags)
    let fd = open(directory.path, O_RDONLY | O_DIRECTORY | O_CLOEXEC)
    guard fd >= 0 else { throw QuickError.unavailable }
    defer { close(fd) }
    guard flock(fd, LOCK_EX | LOCK_NB) == 0 else { throw QuickError.unavailable }
    return try action()
  }

  private func store(_ state: State) throws {
    var options: Data.WritingOptions = .atomic
    #if os(iOS) && !targetEnvironment(simulator)
      options.insert(.completeFileProtection)
    #endif
    try JSONEncoder().encode(state).write(to: file, options: options)
  }

  private func read() throws -> State {
    try JSONDecoder().decode(State.self, from: Data(contentsOf: file))
  }

  private func update<T>(_ change: (inout State) throws -> T) throws -> T {
    try locked {
      var state = try read()
      let result = try change(&state)
      try store(state)
      return result
    }
  }

  func enable(_ access: QuickAccess) throws {
    try locked { try store(State(access: access)) }
  }

  func erase() throws {
    try locked {
      do { try FileManager.default.removeItem(at: file) } catch CocoaError.fileNoSuchFile { return }
    }
  }

  func access() throws -> QuickAccess { try read().access }

  func widgetToken() throws -> UUID { try read().widget }

  func reminder() throws -> QuickReminder? { try read().reminder }

  func select(
    token: UUID, issued: Date, metric: QuickMetric, score: Int, now: Date, zone: TimeZone
  ) throws {
    try update { state in
      guard state.widget == token, (0..<3600).contains(now.timeIntervalSince(issued))
      else { throw QuickError.expired }
      try Self.append(metric, score, now, zone, to: &state)
    }
  }

  func undo(token: UUID, issued: Date, now: Date) throws {
    try update { state in
      guard state.widget == token, let last = state.pending.last, last.id != state.importing,
        (0..<3600).contains(now.timeIntervalSince(issued))
      else { throw QuickError.expired }
      state.pending.removeLast()
      state.widget = UUID()
    }
  }

  private static func append(
    _ metric: QuickMetric, _ score: Int, _ now: Date, _ zone: TimeZone, to state: inout State
  ) throws {
    guard (1...5).contains(score) else { throw QuickError.invalid }
    guard state.access.allows(now, zone: zone) else { throw QuickError.quiet }
    guard state.pending.count < 64 else { throw QuickError.full }
    state.pending.append(
      QuickRating(
        id: UUID(), metric: metric, score: score, date: now, offset: zone.secondsFromGMT(for: now)))
    state.widget = UUID()
  }

  func schedule(
    access: QuickAccess, metric: QuickMetric, date: Date, now: Date, zone: TimeZone
  ) throws -> QuickReminder {
    try update { state in
      guard state.access == access, state.reminder.map({ $0.expires <= now }) ?? true,
        (60...86400).contains(date.timeIntervalSince(now))
      else { throw QuickError.invalid }
      guard access.allows(date, zone: zone) else { throw QuickError.quiet }
      // Match the whole-second precision of the calendar trigger.
      let delivery = Date(timeIntervalSince1970: date.timeIntervalSince1970.rounded(.down))
      let reminder = QuickReminder(id: UUID(), metric: metric, date: delivery)
      state.reminder = reminder
      return reminder
    }
  }

  func cancelReminder(id: UUID) throws {
    try update { state in
      if state.reminder?.id == id { state.reminder = nil }
    }
  }

  func respond(id: UUID, score: Int, authorized: Bool, now: Date, zone: TimeZone) throws {
    try update { state in
      guard let reminder = state.reminder, reminder.id == id, authorized,
        reminder.canRespond(at: now)
      else { throw QuickError.expired }
      try Self.append(reminder.metric, score, now, zone, to: &state)
      state.reminder = nil
    }
  }

  // The vault save and inbox removal can be separated by a process exit.
  func drain(
    access: QuickAccess, alreadySaved: (UUID) -> Bool, save: (QuickRating) throws -> Void
  ) throws {
    try locked {
      var state = try read()
      guard state.access == access else { throw QuickError.expired }
      while let rating = state.pending.first {
        guard (1...5).contains(rating.score), TimeZone(secondsFromGMT: rating.offset) != nil
        else { throw QuickError.invalid }
        if !alreadySaved(rating.id) {
          // Undo must not claim success if we exit after saving to the private vault.
          state.importing = rating.id
          try store(state)
          try save(rating)
        }
        state.importing = nil
        state.pending.removeFirst()
        state.widget = UUID()
        try store(state)
      }
    }
  }
}
