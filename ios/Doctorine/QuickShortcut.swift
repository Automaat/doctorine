import AppIntents
import Combine
import Foundation

enum QuickEvent: String, AppEnum {
  case checkIn, meal, nap, caffeine, hobby

  static let typeDisplayRepresentation: TypeDisplayRepresentation = "Event"
  static let caseDisplayRepresentations: [Self: DisplayRepresentation] = [
    .checkIn: "Rating", .meal: "Meal", .nap: "Nap", .caffeine: "Caffeine", .hobby: "Hobby",
  ]

  var kind: Kind {
    switch self {
    case .checkIn: .checkIn
    case .meal: .meal
    case .nap: .nap
    case .caffeine: .caffeine
    case .hobby: .hobby
    }
  }
}

struct CaptureIntent: AppIntent {
  static let title: LocalizedStringResource = "Open journal capture"
  static let openAppWhenRun = true
  static let authenticationPolicy: IntentAuthenticationPolicy = .requiresAuthentication

  @Parameter(title: "Event", default: .checkIn) var event: QuickEvent
  var inbox: QuickInbox?

  static var parameterSummary: some ParameterSummary {
    Summary("Review \(\.$event) in Doctorine")
  }

  @MainActor
  func perform() async throws -> some IntentResult {
    let access = try (inbox ?? QuickInbox.shared()).access()
    try QuickDraft.shared.open(event: event, access: access, now: Date(), zone: .current)
    return .result()
  }
}

struct CaptureShortcuts: AppShortcutsProvider {
  static var appShortcuts: [AppShortcut] {
    AppShortcut(
      intent: CaptureIntent(),
      phrases: ["Open capture in \(.applicationName)"],
      shortTitle: "Open capture", systemImageName: "square.and.pencil")
  }
}

@MainActor
final class QuickDraft: ObservableObject {
  struct Request: Identifiable {
    let id = UUID()
    let event: QuickEvent
    let generation: UUID
    let created: Date
  }

  static let shared = QuickDraft()
  @Published private(set) var request: Request?

  func open(event: QuickEvent, access: QuickAccess, now: Date, zone: TimeZone) throws {
    guard access.allows(now, zone: zone) else { throw QuickError.quiet }
    request = Request(event: event, generation: access.generation, created: now)
  }

  func cancel() { request = nil }

  func confirm(
    id: UUID, access: QuickAccess?, metric: QuickMetric, score: Int?, now: Date, zone: TimeZone,
    save: (Entry) throws -> Void
  ) throws {
    guard let request, request.id == id, let access, request.generation == access.generation,
      (0..<300).contains(now.timeIntervalSince(request.created)), access.allows(now, zone: zone)
    else { throw QuickError.expired }
    let rating = request.event == .checkIn
    let entry = try Entry(
      kind: request.event.kind, rating: rating ? Rating(rawValue: metric.rawValue) : nil,
      score: rating ? score : nil, date: now, zone: zone)
    try save(entry)
    cancel()
  }
}
