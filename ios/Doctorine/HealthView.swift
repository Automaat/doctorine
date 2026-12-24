import SwiftUI

struct HealthView: View {
  @ObservedObject var session: Session
  @ObservedObject var health: HealthSync
  @State private var client = ""
  @State private var token = ""
  @State private var approved = false
  @State private var confirmErase = false
  @State private var notice: String?

  var body: some View {
    Form {
      if health.storageError {
        Section("Storage unavailable") {
          Text(
            "Lock and unlock Doctorine to retry. Check the paired account before erasing local imports."
          )
        }
      } else if let pairing = health.pairing {
        Section("HealthKit · Client \(pairing.client)") {
          Text("Account \(pairing.account) · \(pairing.origin.absoluteString)")
          Text(
            "Only enabled types are read. Background updates can run while the phone is unlocked. Direct and manual readings take priority."
          )
        }
        ForEach(HealthMetric.allCases, id: \.self) { metric in
          HealthMetricSection(metric: metric, health: health)
        }
      } else if let journal = session.journal {
        Section("Connect Apple Health") {
          Text("Account \(journal.pairing.account) · \(journal.pairing.origin.absoluteString)")
          Text(
            "In Doctorine, grant each desired type and approve a separate client for HealthKit only. Leave journal and other scopes off for this client."
          )
          TextField("HealthKit client number", text: $client)
          SecureField("One-time HealthKit key", text: $token)
          Toggle(
            "Allow background sync of selected types while my phone is unlocked", isOn: $approved)
          Text(
            "Pairing saves a separate device key. Each type stays off until you enable it below.")
          Button("Pair HealthKit") {
            do {
              guard let number = Int32(client) else { throw JournalError.invalidPairing }
              try session.pairHealth(client: number, token: token)
              token = ""
              client = ""
              approved = false
              notice = nil
            } catch {
              notice = "Check your passcode and use a separate HealthKit client number and key."
            }
          }.disabled(!approved || client.isEmpty || token.isEmpty)
        }
      }
      if let notice { Text(notice) }
      if health.pairing != nil || health.storageError {
        Section("Disconnect HealthKit") {
          Text(
            "Revoke the HealthKit client in Doctorine and remove read access in Apple Health. Server history is retained."
          )
          if confirmErase {
            Text(
              "This removes all local HealthKit data, including unresolved batches. Check uncertain uploads in Doctorine first."
            )
            Button("Erase HealthKit key and imports", role: .destructive) {
              do {
                try health.erase()
                notice = nil
              } catch {
                notice = "Could not finish erasing. Revoke the client and retry."
              }
              confirmErase = false
            }
            Button("Cancel") { confirmErase = false }
          } else {
            Button("Disconnect and erase…", role: .destructive) { confirmErase = true }
          }
        }
      }
    }
    .navigationTitle("Apple Health")
    .autocorrectionDisabled()
    #if os(iOS)
      .textInputAutocapitalization(.never)
    #endif
  }
}

private struct HealthMetricSection: View {
  let metric: HealthMetric
  @ObservedObject var health: HealthSync
  @State private var revision = ""
  @State private var failure: String?
  @State private var confirmStop = false

  var body: some View {
    Section(metric.title) {
      if let stream = health.streams[metric] {
        Text(stream.status.message)
        Text("HealthKit · \(metric.unit) · Grant \(stream.revision) · Cursor \(stream.cursor)")
          .font(.footnote).foregroundStyle(.secondary)
        if let date = stream.lastSync {
          Text("Last sync \(date.formatted(date: .abbreviated, time: .shortened))")
        } else {
          Text("No confirmed upload yet")
        }
        if stream.enabled {
          if health.observerErrors.contains(metric) {
            Text("Background updates unavailable. Sync manually or check Apple Health access.")
          }
          Button("Sync now") { health.refresh(metric) }
          if confirmStop {
            Text(
              "Stopping removes the local queue for this type. A sent request can still commit. To start over, revoke and pair a new HealthKit client."
            )
            Button("Stop and remove local queue", role: .destructive) {
              do { try health.disable(metric) } catch {
                failure = "Could not save this change. Revoke access in Doctorine."
              }
              confirmStop = false
            }
            Button("Cancel") { confirmStop = false }
          } else {
            Button("Stop this type…", role: .destructive) { confirmStop = true }
          }
        }
      } else {
        Text(
          "Off · Imports from the start of today in UTC. Enter the approved revision for this type."
        )
        TextField("Consent revision", text: $revision)
        if health.authorizing[metric] != nil {
          Button("Cancel request") { try? health.disable(metric) }
        } else {
          Button("Allow read and upload") {
            guard let number = Int32(revision), number > 0 else {
              failure = "Enter a positive revision."
              return
            }
            failure = nil
            Task {
              do { try await health.enable(metric, revision: number) } catch is CancellationError {
                return
              } catch {
                failure = "Could not enable this type. Check Apple Health and protected storage."
              }
            }
          }.disabled(revision.isEmpty || !health.authorizing.isEmpty)
        }
      }
      if let failure { Text(failure) }
    }
  }
}

extension HealthMetric {
  fileprivate var title: String {
    switch self {
    case .steps: return "Steps"
    case .sleep: return "Time asleep"
    case .restingHeart: return "Resting heart rate"
    case .weight: return "Body mass"
    case .pressure: return "Blood pressure pairs"
    }
  }
}

extension HealthStream.Status {
  fileprivate var message: String {
    switch self {
    case .waiting: return "Waiting for Apple Health"
    case .noReadableData: return "No readable samples. Check read permission or try again later."
    case .current: return "Up to date"
    case .queued: return "Pending upload"
    case .unavailable: return "Read unavailable. Retrying while unlocked."
    case .rejected:
      return "Upload rejected. Check measurements and the device clock, then sync again."
    case .denied: return "Access ended. No retries. Revoke the old client before pairing again."
    case .conflict:
      return
        "Upload paused. Check the cursor and saved records in Doctorine before disconnecting. No changes will be retried."
    case .stopped: return "Off. Pair a new HealthKit client to restart."
    }
  }
}
