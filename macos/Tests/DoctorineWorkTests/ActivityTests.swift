import Foundation
import Testing

@testable import DoctorineWork

private struct Stream {
  var sampler = Sampler()
  var days: [String: Day] = [:]
  var selected = Set(Category.allCases)
  var calendar = Calendar(identifier: .gregorian)
  var base = Date(timeIntervalSince1970: 0)

  init() { calendar.timeZone = .gmt }

  mutating func tick(
    _ second: Int, _ bundle: String? = "com.apple.dt.Xcode",
    process: Int32 = 1, idle: Double = 0
  ) {
    let sample = Sample.foreground(
      at: base.addingTimeInterval(Double(second)), process: process,
      bundle: bundle, idle: idle, selected: selected)
    sampler.observe(sample, selected: selected, calendar: calendar, days: &days)
  }

  var first: [String: Int] { days["1970-01-01"]?.values ?? [:] }
}

@Test func foregroundOnly() {
  var s = Stream()
  s.tick(0)
  s.tick(5, "com.microsoft.VSCode", process: 2)
  s.tick(5, "com.adobe.Photoshop", process: 3)
  s.tick(10, "com.apple.garageband10", process: 4)
  s.tick(15, "unmapped")
  s.tick(20)
  #expect(s.first["active_seconds"] == 15)
  #expect(s.first["coding_seconds"] == 5)
  #expect(s.first["editing_seconds"] == 5)
  #expect(s.first["hobby_seconds"] == 5)
  #expect(s.first["switches"] == 2)
  #expect(s.first["start_second"] == 0)
  #expect(s.first["finish_second"] == 15)
  #expect(s.first["longest_seconds"] == 15)
}

@Test func disabledAndIdle() {
  var s = Stream()
  s.selected = [.coding]
  s.tick(0, "com.adobe.Photoshop")
  s.tick(5)
  s.tick(10, idle: 300)
  for i in stride(from: 15, to: 310, by: 5) { s.tick(i, idle: 600) }
  s.tick(310)
  s.tick(315)
  #expect(s.first["active_seconds"] == 10)
  #expect(s.first["editing_seconds"] == nil)
  #expect(s.first["longest_seconds"] == 5)
  #expect(s.first["breaks"] == 1)
  #expect(s.first["switches"] == 0)
}

@Test func refusalSleepLockAndGaps() {
  var s = Stream()
  s.tick(0, process: 0)
  s.tick(5, idle: .nan)
  #expect(s.days.isEmpty)
  s.tick(10)
  s.tick(15)
  s.sampler.interrupt()
  s.tick(20)
  s.tick(25)
  s.tick(30, process: 0)
  s.tick(35)
  s.tick(3600)
  s.tick(3605)
  #expect(s.first["active_seconds"] == 15)
  #expect(s.first["longest_seconds"] == 5)
  #expect(s.first["breaks"] == 1)
}

@Test func unbundledForegroundIsUnmapped() throws {
  let sample = try #require(
    Sample.foreground(
      at: .distantPast, process: 1, bundle: nil, idle: 0, selected: [.coding]))
  #expect(sample.category == nil)
  var s = Stream()
  s.tick(0, nil)
  s.tick(5)
  s.tick(10)
  #expect(s.first["active_seconds"] == 5)
  #expect(s.first["start_second"] == 5)
}

@Test func midnightAndEvening() {
  var s = Stream()
  s.tick(64797)
  s.tick(64802)
  s.tick(86398)
  s.tick(86403)
  #expect(s.first["active_seconds"] == 7)
  #expect(s.first["evening_seconds"] == 4)
  #expect(s.first["finish_second"] == 86400)
  let next = s.days["1970-01-02"]?.values
  #expect(next?["active_seconds"] == 3)
  #expect(next?["start_second"] == 0)
  #expect(next?["evening_seconds"] == 0)
  #expect(next?["breaks"] == 0)
}

@Test func changesInUTCOffset() throws {
  var s = Stream()
  s.calendar.timeZone = try #require(TimeZone(identifier: "CET"))
  let day = try #require(s.calendar.date(from: DateComponents(year: 2026, month: 10, day: 25)))
  s.base = day
  s.tick(89998)
  s.tick(90003)
  #expect(s.days["2026-10-25"]?.values["finish_second"] == 90000)
  #expect(s.days["2026-10-25"]?.offsetMinutes == 120)
  #expect(s.days["2026-10-26"]?.offsetMinutes == 60)
  #expect(s.days["2026-10-26"]?.values["active_seconds"] == 3)
}
