import AppIntents
import Foundation
import WidgetKit

struct QuickEntry: TimelineEntry {
  let date: Date
  let token: UUID?
}

struct QuickProvider: TimelineProvider {
  func placeholder(in context: Context) -> QuickEntry {
    QuickEntry(date: Date(), token: UUID())
  }

  func getSnapshot(in context: Context, completion: @escaping (QuickEntry) -> Void) {
    completion(placeholder(in: context))
  }

  func getTimeline(in context: Context, completion: @escaping (Timeline<QuickEntry>) -> Void) {
    completion(timeline(inbox: try? QuickInbox.shared(), now: Date()))
  }

  func timeline(inbox: QuickInbox?, now: Date) -> Timeline<QuickEntry> {
    let entry = QuickEntry(date: now, token: try? inbox?.widgetToken())
    let interval: TimeInterval = entry.token == nil ? 300 : 1800
    return Timeline(entries: [entry], policy: .after(now.addingTimeInterval(interval)))
  }
}

struct QuickWidgetIntent: AppIntent {
  static let title: LocalizedStringResource = "Choose a quick rating"
  static let isDiscoverable = false

  @Parameter(title: "Token") var token: String
  @Parameter(title: "Issued") var issued: Date
  @Parameter(title: "Action") var action: String
  @Parameter(title: "Score") var score: Int

  var inbox: QuickInbox?

  init() {}

  init(token: UUID, issued: Date, metric: QuickMetric? = nil, score: Int = 0) {
    self.token = token.uuidString
    self.issued = issued
    self.action = metric?.rawValue ?? "undo"
    self.score = score
  }

  func perform() async throws -> some IntentResult {
    guard let id = UUID(uuidString: token) else { throw QuickError.invalid }
    let store = try inbox ?? QuickInbox.shared()
    if action == "undo" && score == 0 {
      try store.undo(token: id, issued: issued, now: Date())
    } else {
      guard let metric = QuickMetric(rawValue: action) else { throw QuickError.invalid }
      try store.select(
        token: id, issued: issued, metric: metric, score: score, now: Date(), zone: .current)
    }
    return .result()
  }
}
