import Foundation
import UserNotifications
import WidgetKit

final class QuickReminders: NSObject, UNUserNotificationCenterDelegate {
  static let shared = QuickReminders()
  static let categoryID = "DoctorineQuick"
  static let consumed = Notification.Name("DoctorineQuickConsumed")
  static let cancelID = "cancel"
  static let scores = [1, 3, 5]

  static var category: UNNotificationCategory {
    var actions = scores.map {
      UNNotificationAction(
        identifier: "score-\($0)", title: "\($0)/5", options: .authenticationRequired)
    }
    actions.append(
      UNNotificationAction(identifier: cancelID, title: "Cancel", options: .authenticationRequired))
    return UNNotificationCategory(
      identifier: categoryID, actions: actions, intentIdentifiers: [], options: .customDismissAction
    )
  }

  func install() {
    let center = UNUserNotificationCenter.current()
    center.delegate = self
    center.setNotificationCategories([Self.category])
  }

  static func request(for reminder: QuickReminder) -> UNNotificationRequest {
    let content = UNMutableNotificationContent()
    content.title = "Doctorine"
    content.body = "Rate \(reminder.metric.rawValue) or open your journal."
    content.categoryIdentifier = categoryID
    let components = Calendar.current.dateComponents(
      [.year, .month, .day, .hour, .minute, .second], from: reminder.date)
    let trigger = UNCalendarNotificationTrigger(dateMatching: components, repeats: false)
    return UNNotificationRequest(
      identifier: reminder.id.uuidString, content: content, trigger: trigger)
  }

  @MainActor
  func schedule(
    inbox: QuickInbox, access: QuickAccess, metric: QuickMetric, date: Date,
    authorize: () async throws -> Bool = {
      try await UNUserNotificationCenter.current().requestAuthorization(options: .alert)
    },
    stillEnabled: () -> Bool
  ) async throws {
    guard stillEnabled() else { throw QuickError.unavailable }
    guard access.allows(date, zone: .current) else { throw QuickError.quiet }
    guard try await authorize(), stillEnabled() else {
      throw QuickError.unavailable
    }
    let reminder = try inbox.schedule(
      access: access, metric: metric, date: date, now: Date(), zone: .current)
    do {
      try await UNUserNotificationCenter.current().add(Self.request(for: reminder))
      guard try inbox.reminder()?.id == reminder.id else { throw QuickError.expired }
    } catch {
      try cancel(inbox: inbox, id: reminder.id)
      throw error
    }
  }

  func cancel(inbox: QuickInbox, id: UUID) throws {
    defer { refresh(id) }
    try inbox.cancelReminder(id: id)
  }

  func refresh(_ cancelled: UUID?) {
    if let cancelled {
      let center = UNUserNotificationCenter.current()
      center.removePendingNotificationRequests(withIdentifiers: [cancelled.uuidString])
      center.removeDeliveredNotifications(withIdentifiers: [cancelled.uuidString])
    }
    WidgetCenter.shared.reloadTimelines(ofKind: Self.categoryID)
  }

  // A locked dismissal can remove the alert while the protected inbox is unavailable.
  func reconcile(
    inbox: QuickInbox, now: Date,
    outstanding: (String) async -> Bool = { id in
      let center = UNUserNotificationCenter.current()
      let pending = await center.pendingNotificationRequests()
      if pending.contains(where: { $0.identifier == id }) { return true }
      return await center.deliveredNotifications().contains { $0.request.identifier == id }
    }
  ) async throws -> QuickReminder? {
    guard let item = try inbox.reminder() else { return nil }
    guard item.date <= now else { return item }
    if now >= item.expires {
      try cancel(inbox: inbox, id: item.id)
    } else if !(await outstanding(item.id.uuidString)) {
      try inbox.cancelReminder(id: item.id)
    }
    return try inbox.reminder()
  }

  func userNotificationCenter(
    _ center: UNUserNotificationCenter, willPresent notification: UNNotification
  ) async -> UNNotificationPresentationOptions {
    let request = notification.request
    let now = Date()
    guard request.content.categoryIdentifier == Self.categoryID,
      let inbox = try? QuickInbox.shared(), let reminder = try? inbox.reminder(),
      reminder.id.uuidString == request.identifier, reminder.canRespond(at: now),
      (try? inbox.access().allows(now, zone: .current)) == true
    else { return [] }
    return [.banner, .list]
  }

  func userNotificationCenter(
    _ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse
  ) async {
    let request = response.notification.request
    guard request.content.categoryIdentifier == Self.categoryID,
      !(response is UNTextInputNotificationResponse),
      let id = UUID(uuidString: request.identifier), let inbox = try? QuickInbox.shared()
    else { return }
    let authorized = await center.notificationSettings().authorizationStatus == .authorized
    do {
      try Self.apply(
        action: response.actionIdentifier, id: id, inbox: inbox, authorized: authorized,
        now: Date(),
        zone: .current)
      WidgetCenter.shared.reloadTimelines(ofKind: Self.categoryID)
    } catch {
      // A stale or inaccessible prompt must never become a retry for another pairing.
      try? inbox.cancelReminder(id: id)
    }
    await MainActor.run {
      NotificationCenter.default.post(name: Self.consumed, object: id)
    }
  }

  static func apply(
    action: String, id: UUID, inbox: QuickInbox, authorized: Bool, now: Date, zone: TimeZone
  ) throws {
    guard authorized, let score = scores.first(where: { action == "score-\($0)" }) else {
      try inbox.cancelReminder(id: id)
      return
    }
    try inbox.respond(id: id, score: score, authorized: authorized, now: now, zone: zone)
  }
}
