import SwiftUI
import WidgetKit

private struct QuickControls: View {
  let entry: QuickEntry

  var body: some View {
    VStack(spacing: 6) {
      HStack {
        Label("Doctorine", systemImage: "checkmark.circle").font(.headline)
        Spacer()
        if let token = entry.token {
          Button(intent: QuickWidgetIntent(token: token, issued: entry.date)) {
            Label("Undo last", systemImage: "arrow.uturn.backward")
          }.font(.caption)
        }
      }
      if let token = entry.token {
        ForEach(QuickMetric.allCases, id: \.self) { metric in
          HStack(spacing: 4) {
            Text(metric.rawValue.capitalized).font(.caption).lineLimit(1).minimumScaleFactor(0.75)
            Spacer()
            ForEach(1...5, id: \.self) { score in
              Button(
                intent: QuickWidgetIntent(
                  token: token, issued: entry.date, metric: metric, score: score)
              ) {
                Text(String(score)).frame(maxWidth: .infinity, minHeight: 28)
              }
              .buttonStyle(.bordered)
              .accessibilityLabel("\(metric.rawValue) \(score) of 5")
            }
          }
        }
      } else {
        Text("Open and unlock Doctorine to enable or refresh quick ratings.").font(.subheadline)
      }
    }
    .containerBackground(.fill.tertiary, for: .widget)
  }
}

@main
struct QuickWidget: Widget {
  var body: some WidgetConfiguration {
    StaticConfiguration(kind: "DoctorineQuick", provider: QuickProvider()) { entry in
      QuickControls(entry: entry)
    }
    .configurationDisplayName("Quick ratings")
    .description("Choose energy or sleepiness. Undo the latest pending rating before import.")
    .supportedFamilies([.systemMedium])
  }
}
