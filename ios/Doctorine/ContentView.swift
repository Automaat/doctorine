import SwiftUI

struct ContentView: View {
  @ObservedObject var session: Session

  var body: some View {
    NavigationStack {
      Group {
        switch session.screen {
        case .locked:
          VStack(spacing: 20) {
            Image(systemName: "lock.fill").font(.largeTitle).foregroundStyle(.secondary)
            Button("Unlock journal") { Task { await session.unlock() } }
              .buttonStyle(.borderedProminent)
              .disabled(session.authenticating)
            if let warning = session.warning { Text(warning) }
          }.padding()
        case .pairing:
          PairView(session: session)
        case .journal:
          JournalView(session: session)
        case .recovery:
          Form {
            Text("Local data could not be opened. Lock and try again, or erase this installation.")
            EraseSection(session: session)
          }
        }
      }
      .navigationTitle("Doctorine")
      .toolbar {
        if session.screen != .locked {
          Button("Lock") { session.lock() }
        }
      }
    }
    .id(session.screen)
  }
}

private struct PairView: View {
  @ObservedObject var session: Session
  @State private var origin = ""
  @State private var account = ""
  @State private var client = ""
  @State private var revision = ""
  @State private var token = ""
  @State private var approved = false

  var body: some View {
    Form {
      Section("Pair this installation") {
        Text(
          "In Settings → Device sync, approve a new journal-only client. Verify the HTTPS address before entering its key."
        )
        TextField("https://", text: $origin)
        TextField("Account number", text: $account)
        TextField("Client number", text: $client)
        TextField("Journal consent revision", text: $revision)
        SecureField("One-time device key", text: $token)
      }
      Section {
        Toggle("Save and upload journal entries to this account", isOn: $approved)
        Text("Uploads start with your first entry. Other sources stay off.").font(.footnote)
        Button("Pair journal") {
          do {
            guard let account = Int32(account), let client = Int32(client),
              let revision = Int32(revision)
            else { throw JournalError.invalidPairing }
            let pairing = try Pairing(
              origin: origin, account: account, client: client, journalRevision: revision)
            try session.pair(pairing, token: token)
            token = ""
          } catch {
            session.warning = "Check your pairing details and device passcode."
          }
        }.disabled(!approved || token.isEmpty)
        if let warning = session.warning { Text(warning) }
      }
    }
    .autocorrectionDisabled()
    #if os(iOS)
      .textInputAutocapitalization(.never)
    #endif
  }
}

private struct JournalView: View {
  @ObservedObject var session: Session
  @ObservedObject private var draft = QuickDraft.shared
  @State private var editing: Entry?
  @State private var confirmed = ""

  private func resolve(_ action: Journal.Resolution) {
    do {
      guard let cursor = Int64(confirmed) else { throw JournalError.conflict }
      try session.resolve(action, cursor: cursor)
      confirmed = ""
      editing = nil
    } catch {
      session.warning = "Check the cursor and protected storage."
    }
  }

  var body: some View {
    if let journal = session.journal {
      Form {
        Section("Account \(journal.pairing.account) · Client \(journal.pairing.client)") {
          Text(journal.pairing.origin.absoluteString).font(.footnote)
          if journal.denied {
            Text(
              "Access denied or expired. Uploads and edits stopped. Review saved entries here and check Device sync before erasing."
            )
          } else if journal.paused, let item = journal.pending.first {
            Text(
              "Upload rejected. Refresh Device sync and enter the current cursor. Review \(item.id) in Doctorine before setting it aside. That keeps all edits for this entry local."
            )
            TextField("Verified cursor", text: $confirmed)
            Button("Retry this entry") { resolve(.retry) }
            Button("Set aside and resume other uploads") { resolve(.setAside) }
          } else if journal.pending.isEmpty {
            Label("No pending uploads", systemImage: "checkmark.circle")
          } else {
            Text(
              "\(journal.pending.count) queued · \(session.syncing ? "Uploading" : "Waiting to retry")"
            )
          }
          if let warning = session.warning { Text(warning) }
        }
        if !journal.denied {
          Editor(session: session, editing: $editing)
            .id(editing?.id)
          QuickCaptureSection(
            access: journal.quickAccess, configure: session.configureQuick,
            currentAccess: { session.quickAccess })
        }
        if let health = session.health {
          Section("Optional imports") {
            NavigationLink("Apple Health") {
              HealthView(session: session, health: health)
            }
          }
        }
        Section("History on this device") {
          Text("Only entries from this installation. Other devices and Telegram are excluded.")
            .font(.footnote).foregroundStyle(.secondary)
          if journal.history.isEmpty { Text("No entries yet.").foregroundStyle(.secondary) }
          ForEach(journal.newestFirst) { item in
            VStack(alignment: .leading, spacing: 5) {
              Text(item.summary).font(.headline)
              Text(item.observedAt.replacingOccurrences(of: "T", with: " ")).font(
                .caption.monospacedDigit())
              if journal.conflicts.contains(item.id) {
                Text("Set aside · resolve in Doctorine")
              } else if !journal.denied {
                Button("Edit") { editing = item }
                  .disabled(journal.paused && journal.pending.first?.id == item.id)
              }
            }
          }
        }
        EraseSection(session: session)
      }
      .sheet(
        item: Binding<QuickDraft.Request?>(
          get: {
            guard let request = draft.request, request.generation == session.quickAccess?.generation
            else { return nil }
            return request
          },
          set: { if $0 == nil { draft.cancel() } })
      ) { request in
        QuickConfirmation(
          request: request, currentAccess: { session.quickAccess }, save: session.save)
      }
    }
  }
}

private struct Editor: View {
  @ObservedObject var session: Session
  @Binding var editing: Entry?
  @State private var kind = Kind.checkIn
  @State private var rating = Rating.energy
  @State private var score: Int?
  @State private var date = Date()
  @State private var customTime = false

  var body: some View {
    Section(editing == nil ? "New entry" : "Edit entry") {
      Picker("Event", selection: $kind) {
        ForEach(Kind.allCases, id: \.self) { Text($0.title).tag($0) }
      }
      if kind == .checkIn {
        Picker("Rating", selection: $rating) {
          ForEach(Rating.allCases, id: \.self) { Text($0.title).tag($0) }
        }
        Picker("Score", selection: $score) {
          ForEach(1...5, id: \.self) { Text(String($0)).tag(Optional($0)) }
        }.pickerStyle(.segmented)
      }
      if editing == nil { Toggle("Choose time", isOn: $customTime) }
      if let editing {
        DatePicker("When (\(editing.offset))", selection: $date)
          .environment(\.timeZone, editing.recordedZone)
      } else if customTime {
        DatePicker("When", selection: $date)
      }
      Button(editing == nil ? "Save entry" : "Save changes") {
        do {
          let entry = try Entry(
            kind: kind, rating: kind == .checkIn ? rating : nil,
            score: kind == .checkIn ? score : nil,
            date: customTime || editing != nil ? date : Date(), replacing: editing)
          try session.save(entry)
          score = nil
          customTime = false
          editing = nil
        } catch { session.warning = "Entry not saved. Check the score and device storage." }
      }.disabled(kind == .checkIn && score == nil)
      if editing != nil {
        Button("Cancel edit") { editing = nil }
      }
    }
    .onAppear {
      guard let editing else { return }
      kind = editing.kind
      date = editing.instant ?? Date()
      if let (key, value) = editing.scores?.first, let field = Rating(rawValue: key) {
        rating = field
        score = value
      }
    }
  }
}

private struct EraseSection: View {
  @ObservedObject var session: Session
  @State private var confirm = false

  var body: some View {
    Section("Disconnect") {
      if confirm {
        Text(
          "Remove journal and Apple Health keys, history, pending entries, quick ratings and reminders? Revoke both clients separately in Doctorine. Server records remain."
        )
        Button("Erase this device and sign out", role: .destructive) { session.erase() }
        Button("Cancel") { confirm = false }
      } else {
        Button("Sign out or change account", role: .destructive) { confirm = true }
      }
    }
  }
}
