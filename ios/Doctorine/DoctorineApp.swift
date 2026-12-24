import SwiftUI
import UIKit

@MainActor
final class DoctorineDelegate: NSObject, UIApplicationDelegate {
  let session = Session(
    health: HealthSync(
      reader: AppleHealthReader(),
      vault: HealthVault(
        directory: URL.applicationSupportDirectory.appendingPathComponent("PrivateHealth")),
      keys: HealthKeychain(),
      unlocked: { UIApplication.shared.isProtectedDataAvailable }),
    quickInbox: try? QuickInbox.shared(), quickChanged: QuickReminders.shared.refresh)

  func application(
    _ application: UIApplication,
    didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]? = nil
  ) -> Bool {
    QuickReminders.shared.install()
    // A HealthKit wake can launch the app without presenting a scene.
    session.resumeBackgroundHealth()
    return true
  }

  func applicationProtectedDataWillBecomeUnavailable(_ application: UIApplication) {
    session.lock()
  }

  func applicationProtectedDataDidBecomeAvailable(_ application: UIApplication) {
    session.resumeBackgroundHealth()
  }
}

@main
struct DoctorineApp: App {
  @UIApplicationDelegateAdaptor(DoctorineDelegate.self) private var delegate
  private var session: Session { delegate.session }
  @State private var covers: [UIView] = []

  var body: some Scene {
    WindowGroup {
      ContentView(session: session)
        .privacySensitive()
        .onReceive(
          NotificationCenter.default.publisher(for: UIApplication.willResignActiveNotification)
        ) { _ in
          cover()
          session.resignActive()
        }
        .onReceive(
          NotificationCenter.default.publisher(for: UIApplication.didEnterBackgroundNotification)
        ) { _ in
          cover()
          session.lockJournal()
        }
        .onReceive(
          NotificationCenter.default.publisher(
            for: UIApplication.protectedDataWillBecomeUnavailableNotification)
        ) { _ in
          cover()
        }
        .onReceive(
          NotificationCenter.default.publisher(for: UIApplication.didBecomeActiveNotification)
        ) { _ in
          session.becomeActive()
          for view in covers { view.removeFromSuperview() }
          covers = []
        }
    }
  }

  // Install an opaque cover synchronously, before UIKit captures the switcher snapshot.
  private func cover() {
    for scene in UIApplication.shared.connectedScenes.compactMap({ $0 as? UIWindowScene }) {
      for window in scene.windows where !covers.contains(where: { $0.superview === window }) {
        let view = UIView(frame: window.bounds)
        view.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        view.backgroundColor = .systemBackground
        window.addSubview(view)
        covers.append(view)
        window.endEditing(true)
      }
    }
  }
}
