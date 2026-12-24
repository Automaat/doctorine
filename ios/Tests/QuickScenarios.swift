import Foundation
import UserNotifications
import WidgetKit

#if canImport(XCTest)
  import XCTest
  @testable import Doctorine

  final class QuickCaptureTests: XCTestCase {
    func testQuickEmbeddedWidget() throws {
      let plugins = try XCTUnwrap(Bundle.main.builtInPlugInsURL)
      let widget = try XCTUnwrap(
        Bundle(url: plugins.appendingPathComponent("DoctorineWidgets.appex")))
      let info = try XCTUnwrap(widget.infoDictionary?["NSExtension"] as? [String: Any])
      XCTAssertEqual(info["NSExtensionPointIdentifier"] as? String, "com.apple.widgetkit-extension")
      XCTAssertEqual(widget.bundleIdentifier, "com.automaat.Doctorine.Widgets")
      let executable = try XCTUnwrap(widget.executableURL)
      XCTAssertTrue(FileManager.default.fileExists(atPath: executable.path))
    }

    func testQuickProtectedHandoff() throws { try QuickScenarios.handoff() }
    func testQuickBoundaries() throws { try QuickScenarios.boundaries() }
    func testQuickLocalReminderActions() async throws { try await QuickScenarios.reminders() }
    @MainActor func testQuickWidgetAndCaptureIntents() async throws {
      try await QuickScenarios.intents()
    }
  }
#else
  @main
  struct QuickLocalTests {
    static func main() async throws {
      if CommandLine.arguments.contains("--handoff-regressions") {
        try await QuickScenarios.reminders()
        try await QuickSessionScenarios().interruptedSave()
        try await QuickScenarios.intents()
        print("Reminder, interrupted acknowledgment, widget and shortcut regressions passed")
        return
      }
      try QuickScenarios.handoff()
      try QuickScenarios.boundaries()
      try await QuickScenarios.reminders()
      try await QuickScenarios.intents()
      let session = QuickSessionScenarios()
      try await session.interruptedSave()
      try await session.authentication()
      try await session.denial()
      try await session.pairingChange()
      try await session.optOut()
      print("Nine synthetic quick capture scenarios passed")
    }
  }
#endif

struct QuickFailure: Error { let line: UInt }

func expect(_ value: @autoclosure () throws -> Bool, line: UInt = #line) throws {
  guard try value() else { throw QuickFailure(line: line) }
}

func reject<T>(_ action: @autoclosure () throws -> T, line: UInt = #line) throws {
  do { _ = try action() } catch { return }
  throw QuickFailure(line: line)
}

private enum QuickScenarios {
  static let noon = Date(timeIntervalSince1970: 12 * 3600)

  static func temporaryInbox() -> QuickInbox {
    #if canImport(XCTest)
      let root = FileManager.default.temporaryDirectory
    #else
      let root = URL(fileURLWithPath: CommandLine.arguments[0]).deletingLastPathComponent()
    #endif
    return QuickInbox(directory: root.appendingPathComponent(UUID().uuidString))
  }

  static func handoff() throws {
    let inbox = temporaryInbox()
    defer { try? FileManager.default.removeItem(at: inbox.directory) }
    try reject(inbox.widgetToken())
    let access = QuickAccess(quietStart: 22, quietEnd: 7)
    try inbox.enable(access)
    try expect(try inbox.access() == access)
    let token = try inbox.widgetToken()
    func tap(_ token: UUID, _ score: Int) throws {
      try inbox.select(
        token: token, issued: noon, metric: .energy, score: score, now: noon, zone: .gmt)
    }
    try tap(token, 4)
    try reject(tap(token, 2))
    let undo = try inbox.widgetToken()
    try inbox.undo(token: undo, issued: noon, now: noon)
    try reject(inbox.undo(token: undo, issued: noon, now: noon))
    try tap(inbox.widgetToken(), 3)
    let nextOwner = QuickAccess(quietStart: 22, quietEnd: 7)
    var receipts = [UUID: QuickRating]()
    try reject(
      inbox.drain(access: nextOwner, alreadySaved: { _ in false }, save: { receipts[$0.id] = $0 }))
    try expect(receipts.isEmpty)
    try reject(
      inbox.drain(
        access: access, alreadySaved: { _ in false },
        save: { item in
          receipts[item.id] = item
          throw QuickError.unavailable
        }))
    let reopened = QuickInbox(directory: inbox.directory)
    var retries: [UUID] = []
    try reopened.drain(
      access: access,
      alreadySaved: { id in
        retries.append(id)
        return receipts[id] != nil
      }, save: { _ in throw QuickFailure(line: #line) })
    try reopened.drain(
      access: access, alreadySaved: { _ in false },
      save: { _ in
        throw QuickFailure(line: #line)
      })
    try expect(receipts.count == 1 && retries == Array(receipts.keys))
    try expect(receipts.values.first?.score == 3 && receipts.values.first?.metric == .energy)
    let old = try inbox.widgetToken()
    try inbox.erase()
    try inbox.erase()
    try reject(tap(old, 1))
    try inbox.enable(nextOwner)
    try reject(tap(old, 1))
    try inbox.drain(
      access: nextOwner, alreadySaved: { _ in false },
      save: { _ in
        throw QuickFailure(line: #line)
      })
  }

  static func boundaries() throws {
    let inbox = temporaryInbox()
    defer { try? FileManager.default.removeItem(at: inbox.directory) }
    let access = QuickAccess(quietStart: 22, quietEnd: 7)
    try inbox.enable(access)
    let token = try inbox.widgetToken()
    func tap(_ score: Int, at: Date, issued: Date) throws {
      try inbox.select(
        token: token, issued: issued, metric: .sleepiness, score: score, now: at, zone: .gmt)
    }
    let night = noon.addingTimeInterval(10 * 3600)
    try reject(tap(0, at: noon, issued: noon))
    try reject(tap(6, at: noon, issued: noon))
    try reject(tap(1, at: night, issued: night))
    try reject(tap(1, at: noon, issued: noon.addingTimeInterval(1)))
    try reject(tap(1, at: noon, issued: noon.addingTimeInterval(-3600)))
    try expect(!access.allows(noon.addingTimeInterval(-6 * 3600), zone: .gmt))
    try expect(access.allows(noon.addingTimeInterval(-5 * 3600), zone: .gmt))
    try expect(!QuickAccess(quietStart: 12, quietEnd: 13).allows(noon, zone: .gmt))
    try expect(QuickMetric(rawValue: "symptom") == nil && QuickEvent(rawValue: "symptom") == nil)
    try tap(5, at: noon, issued: noon)
    try reject(
      inbox.undo(token: inbox.widgetToken(), issued: noon, now: noon.addingTimeInterval(3600)))
    try inbox.erase()
    try reject(inbox.access())
  }

  static func reminders() async throws {
    let inbox = temporaryInbox()
    defer { try? FileManager.default.removeItem(at: inbox.directory) }
    let access = QuickAccess(quietStart: 22, quietEnd: 7)
    try inbox.enable(access)
    func schedule(_ date: Date = noon) throws -> QuickReminder {
      try inbox.schedule(
        access: access, metric: .sleepiness, date: date, now: noon.addingTimeInterval(-120),
        zone: .gmt)
    }
    func apply(_ action: String, _ id: UUID, allowed: Bool = true, at: Date = noon) throws {
      try QuickReminders.apply(
        action: action, id: id, inbox: inbox, authorized: allowed, now: at, zone: .gmt)
    }
    try reject(schedule(noon.addingTimeInterval(10 * 3600)))
    let first = try schedule(noon.addingTimeInterval(0.75))
    try expect(first.canRespond(at: noon))
    let request = QuickReminders.request(for: first)
    try expect(request.content.userInfo.isEmpty && request.identifier == first.id.uuidString)
    try expect(request.trigger?.repeats == false)
    try expect(
      QuickReminders.category.actions.map(\.identifier) == [
        "score-1", "score-3", "score-5", "cancel",
      ])
    try expect(
      QuickReminders.category.actions.allSatisfy {
        !($0 is UNTextInputNotificationAction) && $0.options.contains(.authenticationRequired)
      })
    let future = try await QuickReminders.shared.reconcile(
      inbox: inbox, now: noon.addingTimeInterval(-1), outstanding: { _ in false })
    try expect(future?.id == first.id)
    let delivered = try await QuickReminders.shared.reconcile(
      inbox: inbox, now: noon, outstanding: { $0 == first.id.uuidString })
    try expect(delivered?.id == first.id)
    try reject(schedule())
    try apply("score-3", first.id, allowed: false)
    try reject(apply("score-3", first.id))
    for action in ["cancel", "text", "score-0", "score-6", "symptom"] {
      let item = try schedule()
      try apply(action, item.id)
      try reject(apply("score-1", item.id))
    }
    let dismissed = try schedule()
    let cleared = try await QuickReminders.shared.reconcile(
      inbox: inbox, now: noon.addingTimeInterval(30), outstanding: { _ in false })
    try expect(cleared == nil)
    try reject(apply("score-1", dismissed.id))
    let expired = try schedule()
    try reject(apply("score-1", expired.id, at: noon.addingTimeInterval(900)))
    let replacement = try inbox.schedule(
      access: access, metric: .energy, date: noon.addingTimeInterval(1200),
      now: expired.expires, zone: .gmt)
    try inbox.cancelReminder(id: expired.id)
    try expect(try inbox.reminder()?.id == replacement.id)
    try inbox.cancelReminder(id: replacement.id)
    let active = try schedule()
    try reject(apply("score-1", expired.id))
    try apply("score-5", active.id)
    try reject(apply("score-5", active.id))
    var items = [QuickRating]()
    try inbox.drain(access: access, alreadySaved: { _ in false }, save: { items.append($0) })
    try expect(items.count == 1 && items.first?.score == 5 && items.first?.metric == .sleepiness)
    let stale = try schedule()
    try inbox.erase()
    try inbox.enable(QuickAccess(quietStart: 22, quietEnd: 7))
    try reject(apply("score-5", stale.id))
  }

  @MainActor
  static func intents() async throws {
    let inbox = temporaryInbox()
    let draft = QuickDraft.shared
    defer {
      draft.cancel()
      try? FileManager.default.removeItem(at: inbox.directory)
    }
    let hour = Calendar.current.component(.hour, from: Date())
    let access = QuickAccess(quietStart: (hour + 4) % 24, quietEnd: (hour + 5) % 24)
    try inbox.enable(access)
    let provider = QuickProvider()
    try expect(provider.timeline(inbox: nil, now: Date()).entries.first?.token == nil)
    let timeline = provider.timeline(inbox: inbox, now: Date())
    guard let entry = timeline.entries.first, let token = entry.token else {
      throw QuickFailure(line: #line)
    }
    var tap = QuickWidgetIntent(token: token, issued: entry.date, metric: .energy, score: 2)
    tap.inbox = inbox
    _ = try await tap.perform()
    do {
      _ = try await tap.perform()
      throw QuickFailure(line: #line)
    } catch QuickError.expired {}
    var ratings: [QuickRating] = []
    try inbox.drain(access: access, alreadySaved: { _ in false }, save: { ratings.append($0) })
    try expect(ratings.count == 1 && ratings.first?.score == 2)

    var shortcut = CaptureIntent()
    shortcut.inbox = inbox
    _ = try await shortcut.perform()
    try expect(draft.request?.event == .checkIn)
    draft.cancel()
    shortcut.event = .nap
    _ = try await shortcut.perform()
    guard let request = draft.request else { throw QuickFailure(line: #line) }
    var entries: [Entry] = []
    func confirm(_ access: QuickAccess?, at date: Date = Date()) throws {
      try draft.confirm(
        id: request.id, access: access, metric: .energy, score: nil, now: date, zone: .current
      ) { entries.append($0) }
    }
    try reject(confirm(nil))
    try reject(confirm(QuickAccess(quietStart: access.quietStart, quietEnd: access.quietEnd)))
    try reject(confirm(access, at: request.created.addingTimeInterval(300)))
    try expect(entries.isEmpty)
    try confirm(access)
    try reject(confirm(access))
    try expect(entries.count == 1 && entries.first?.kind == .nap && entries.first?.scores == nil)
    _ = try await shortcut.perform()
    draft.cancel()
    try expect(draft.request == nil && entries.count == 1)
  }
}
