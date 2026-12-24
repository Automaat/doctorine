import SwiftUI

struct QuickCaptureSection: View {
  let access: QuickAccess?
  let configure: (QuickAccess?) throws -> Void
  let currentAccess: () -> QuickAccess?
  @State private var start = 22
  @State private var end = 7
  @State private var metric = QuickMetric.energy
  @State private var date = Date().addingTimeInterval(3600)
  @State private var message: String?
  @State private var scheduling = false
  @State private var reminder: QuickReminder?

  var body: some View {
    Section("Quick capture") {
      if let access {
        Text("Quiet from \(access.quietStart):00 to \(access.quietEnd):00 local time.")
        Text("Add the Quick ratings widget or use Open journal capture in Shortcuts.")
        if let reminder {
          Text("One reminder · \(reminder.date.formatted())")
          Button("Cancel reminder") {
            do {
              try QuickReminders.shared.cancel(inbox: QuickInbox.shared(), id: reminder.id)
              self.reminder = nil
              message = nil
            } catch { message = "Unlock and retry cancellation." }
          }
        } else {
          Picker("Reminder", selection: $metric) {
            ForEach(QuickMetric.allCases, id: \.self) {
              Text($0.rawValue.capitalized).tag($0)
            }
          }
          DatePicker("Once", selection: $date, in: Date()...Date().addingTimeInterval(86400))
          Button("Schedule one local reminder") {
            scheduling = true
            Task {
              defer { scheduling = false }
              do {
                try await QuickReminders.shared.schedule(
                  inbox: QuickInbox.shared(), access: access, metric: metric, date: date,
                  stillEnabled: { currentAccess() == access })
                try await refresh()
              } catch QuickError.quiet {
                message = "Choose a time outside quiet hours."
              } catch {
                message =
                  "Check notification permission, unlock and choose a time at least a minute ahead."
              }
            }
          }.disabled(scheduling)
        }
        Button("Disable and discard pending quick ratings", role: .destructive) {
          do {
            try configure(nil)
            reminder = nil
            message = nil
          } catch { message = "Unlock and retry disabling quick capture." }
        }
      } else {
        Text(
          "Allow energy and sleepiness from the widget and open drafts from Shortcuts. Ratings wait on this device until you open your unlocked journal. Reminders are optional."
        )
        Stepper("Quiet from \(start):00", value: $start, in: 0...23)
        Stepper("Quiet until \(end):00", value: $end, in: 0...23)
        Button("Enable quick capture") {
          do {
            try configure(QuickAccess(quietStart: start, quietEnd: end))
            message = nil
          } catch { message = "Quick capture unavailable. Check protected storage." }
        }.disabled(start == end)
      }
      if let message { Text(message).font(.footnote) }
    }
    .onReceive(NotificationCenter.default.publisher(for: QuickReminders.consumed)) { notice in
      if let id = notice.object as? UUID, reminder?.id == id { reminder = nil }
    }
    .task(id: currentAccess()?.generation) {
      guard currentAccess() != nil else { return }
      do { try await refresh() } catch { message = "Check protected storage and unlock again." }
    }
    .task(id: reminder?.id) {
      guard let reminder else { return }
      do {
        try await Task.sleep(for: .seconds(max(0, reminder.expires.timeIntervalSinceNow)))
        try Task.checkCancellation()
        try await refresh()
      } catch is CancellationError {
        return
      } catch { message = "Check protected storage and unlock again." }
    }
  }

  private func refresh() async throws {
    guard let access, currentAccess() == access else { return }
    let current = try await QuickReminders.shared.reconcile(inbox: QuickInbox.shared(), now: Date())
    guard currentAccess() == access else { return }
    reminder = current
    message = nil
  }
}

struct QuickConfirmation: View {
  let request: QuickDraft.Request
  let currentAccess: () -> QuickAccess?
  let save: (Entry) throws -> Void

  @State private var metric = QuickMetric.energy
  @State private var score: Int?
  @State private var failed = false

  var body: some View {
    NavigationStack {
      Form {
        Text(request.event.kind.title)
        if request.event == .checkIn {
          Picker("Rating", selection: $metric) {
            ForEach(QuickMetric.allCases, id: \.self) {
              Text($0.rawValue.capitalized).tag($0)
            }
          }
          Picker("Score", selection: $score) {
            ForEach(1...5, id: \.self) { Text(String($0)).tag(Optional($0)) }
          }.pickerStyle(.segmented)
        }
        Button("Confirm and save now") {
          do {
            try QuickDraft.shared.confirm(
              id: request.id, access: currentAccess(), metric: metric, score: score, now: Date(),
              zone: .current, save: save)
          } catch { failed = true }
        }.disabled(request.event == .checkIn && score == nil)
        Button("Cancel", role: .cancel) { QuickDraft.shared.cancel() }
        if failed { Text("Entry not saved. Cancel and reopen the shortcut.") }
      }
      .navigationTitle("Review entry")
      .privacySensitive()
    }
  }
}
