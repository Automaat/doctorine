import AppKit

struct Playback {
  private var previous: (at: Date, position: Double)?
  private(set) var listening = Listening()

  mutating func sample(at: Date, position: Double?) throws {
    defer { previous = position.map { (at, $0) } }
    guard let position, let previous else { return }
    let elapsed = at.timeIntervalSince(previous.at)
    let advance = position - previous.position
    guard elapsed > 0, elapsed <= 3, advance > 0, abs(advance - elapsed) < 0.25 else { return }
    try listening.record(
      start: previous.at, end: previous.at.addingTimeInterval(min(advance, elapsed)))
  }

  @MainActor static func observe(seconds: Int) async throws -> Listening {
    guard (2...3600).contains(seconds),
      let script = NSAppleScript(
        source: """
          if application id "com.apple.Music" is not running then return -1
          tell application id "com.apple.Music"
              if player state is not playing then return -1
              if cloud status of current track is not subscription then return -1
              return player position
          end tell
          """)
    else { throw MusicError.invalid }
    return try await capture(seconds: seconds) {
      var error: NSDictionary?
      let response = script.executeAndReturnError(&error)
      guard error == nil else { throw MusicError.unavailable }
      let position = response.doubleValue
      return position < 0 ? nil : position
    }
  }

  @MainActor static func capture(seconds: Int, readPosition: () throws -> Double?) async throws
    -> Listening
  {
    var playback = Playback()
    let deadline = ContinuousClock.now.advanced(by: .seconds(seconds))
    repeat {
      let position = try readPosition()
      try playback.sample(at: Date(), position: position)
      try await Task.sleep(for: .seconds(1))
    } while ContinuousClock.now < deadline
    return playback.listening
  }
}
