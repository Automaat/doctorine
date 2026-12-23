import SwiftUI
import UIKit

@main
struct DoctorineApp: App {
  @StateObject private var session = Session()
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
          session.lock()
        }
        .onReceive(
          NotificationCenter.default.publisher(
            for: UIApplication.protectedDataWillBecomeUnavailableNotification)
        ) { _ in
          cover()
          session.lock()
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
