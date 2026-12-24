import SwiftUI

struct QuickCaptureSection: View {
  let access: QuickAccess?
  let configure: (QuickAccess?) throws -> Void
  let currentAccess: () -> QuickAccess?
  let save: (Entry) throws -> Void

  @ObservedObject private var draft = QuickDraft.shared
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
              refresh()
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
                refresh()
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
            draft.cancel()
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
            refresh()
          } catch { message = "Quick capture unavailable. Check protected storage." }
        }.disabled(start == end)
      }
      if let message { Text(message).font(.footnote) }
    }
    .onAppear { if access != nil { refresh() } }
    .sheet(
      item: Binding<QuickDraft.Request?>(
        get: {
          guard let request = draft.request, request.generation == access?.generation else {
            return nil
          }
          return request
        },
        set: { if $0 == nil { draft.cancel() } })
    ) { request in
      QuickConfirmation(request: request, currentAccess: currentAccess, save: save)
    }
  }

  private func refresh() {
    do {
      reminder = try QuickInbox.shared().reminder()
      message = nil
    } catch { message = "Quick capture unavailable. Check protected storage." }
  }
}

private struct QuickConfirmation: View {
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
