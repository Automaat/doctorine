import SwiftUI

@main
struct DoctorineWork: App {
  init() {
    // SwiftPM launches an unbundled executable. Its window must accept keyboard focus.
    NSApplication.shared.setActivationPolicy(.regular)
  }

  var body: some Scene {
    Window("Doctorine · Work and hobbies", id: "work") {
      ControlPanel().frame(minWidth: 520, minHeight: 600)
    }
  }
}

final class PairingForm: ObservableObject {
  @Published var origin = ""
  @Published var account = ""
  @Published var client = ""
  @Published var revision = ""
  @Published var token = ""
  @Published var cursor = ""
  @Published var confirmWipe = false
}

struct ControlPanel: View {
  @StateObject private var agent = Agent()
  @StateObject private var form = PairingForm()

  var body: some View {
    Form {
      Section("Work and hobby totals") {
        Text(agent.status).bold()
        Text(
          "Only the foreground app counts. Every 5 seconds, check its category and time since input. Ignore unmapped apps and idle time after 5 minutes. Breaks begin at 5 minutes. Evening starts at 18:00."
        )
        Text(
          "Only daily totals leave this Mac. No screen content, keystrokes, titles or app history.")
      }
      if let state = agent.queue {
        Section("Account \(state.grant.account) · Client \(state.grant.client)") {
          Text(state.grant.origin.absoluteString)
          Text("Work consent revision \(state.grant.workRevision) · Last receipt \(state.cursor)")
          if state.selectedCursor != nil {
            Text("Selected upload cursor \(state.uploadCursor)")
          }
          if let latest = state.days.keys.max(), let day = state.days[latest] {
            Text("Latest day \(latest) · \(day.values["active_seconds"] ?? 0) active seconds")
          }
          Text(
            "Days with changes: \(state.days.values.filter(\.dirty).count) · Set aside: \(state.conflicts.count)"
          )
          if let day = state.pendingDay { Text("Pending receipt for \(day)") }
          if let stop = state.stop { Text(stop.rawValue).bold() }
          if state.stop == .conflict || state.stop == .proxy
            || (!agent.running && state.canReviewHeldDays)
          {
            Text(
              "Refresh Settings → Device sync and verify this client’s cursor before confirming.")
            TextField("Confirmed server cursor", text: $form.cursor)
            Group {
              if state.canReviewHeldDays {
                Button("Correct upload cursor only") {
                  agent.resolve(cursor: form.cursor)
                  form.cursor = ""
                }
                Text("Retry only a day missing from Doctorine. Leave owner corrections set aside.")
                ForEach(state.conflicts.sorted(), id: \.self) { day in
                  Button("Queue \(day) for retry") {
                    agent.resolve(cursor: form.cursor, retry: day)
                    form.cursor = ""
                  }
                }
              } else {
                Button(
                  state.stop == .proxy
                    ? "I verified the proxy fix and original grant · Allow retry"
                    : "Set aside this day and use the confirmed cursor"
                ) {
                  agent.resolve(cursor: form.cursor)
                  form.cursor = ""
                }
              }
            }.disabled(!state.acceptsCursor(Int(form.cursor)))
          }
        }
        Section("Collect while running") {
          ForEach(Category.allCases, id: \.self) { category in
            Toggle(
              isOn: Binding(
                get: { agent.selected.contains(category) },
                set: { enabled in
                  if enabled {
                    agent.selected.insert(category)
                  } else {
                    agent.selected.remove(category)
                  }
                }
              )
            ) {
              Text(category.rawValue.capitalized)
              Text(category.apps.joined(separator: ", ")).font(.caption)
            }.disabled(agent.running)
          }
          Text(
            "Changes apply to future observations. Starting also sends previously queued totals for this account."
          )
          if agent.running {
            Button("Pause collection and uploads") { agent.pause() }
          } else {
            Button("Start collection and sync") { agent.start() }
              .disabled(agent.selected.isEmpty || state.stop != nil)
          }
        }
      } else {
        Section("Device sync") {
          Button("Load existing pairing from Keychain") { agent.restore() }
          Text(
            "For a new pairing approve only Work and hobby totals in Doctorine Settings. Verify the trusted site before entering its key."
          )
          TextField("HTTPS origin", text: $form.origin)
          TextField("Account number", text: $form.account)
          TextField("Client number", text: $form.client)
          TextField("Work consent revision", text: $form.revision)
          SecureField("Device key", text: $form.token)
          Button("Save pairing in Keychain") {
            agent.pair(
              account: form.account, client: form.client, revision: form.revision,
              origin: form.origin, token: form.token)
            form.token = ""
          }
        }
      }
      Section("Disconnect") {
        Text(
          "Revoke the client in Doctorine Settings → Device sync. Wiping here cannot revoke a remote key or undo an upload."
        )
        Button("Wipe local data…", role: .destructive) { form.confirmWipe = true }
          .confirmationDialog(
            "Delete this pairing and all queued totals?", isPresented: $form.confirmWipe
          ) {
            Button("Delete permanently", role: .destructive) {
              agent.wipe()
              form.origin = ""
              form.account = ""
              form.client = ""
              form.revision = ""
              form.token = ""
              form.cursor = ""
            }
          }
      }
    }
    .formStyle(.grouped)
    .onDisappear {
      form.token = ""
      agent.pause()
    }
  }
}
