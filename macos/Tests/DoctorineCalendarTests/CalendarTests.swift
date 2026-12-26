import Testing

@Test func calendarAuthorization() async throws { try await Scenarios.authorization() }
@Test func calendarProviderToUI() async throws { try await Scenarios.providerToUI() }
@Test func calendarEmptyPages() async throws { try await Scenarios.emptyPages() }
@Test func calendarSnapshots() async throws { try await Scenarios.snapshots() }
@Test func calendarRetry() async throws { try await Scenarios.retry() }
@Test func calendarConflictRecovery() async throws { try await Scenarios.conflictRecovery() }
@Test func calendarTimeoutRecovery() async throws { try await Scenarios.timeoutRecovery() }
@Test func calendarCursorCorrections() async throws { try await Scenarios.cursorCorrections() }
@Test func calendarPairingMismatch() async throws { try await Scenarios.pairingMismatch() }
@Test func calendarSpeculativePeers() async throws { try await Scenarios.speculativePeers() }
@Test func calendarEventBoundaries() async throws { try await Scenarios.eventBoundaries() }
@Test func calendarReplayOriginal() async throws { try await Scenarios.replayOriginal() }
@Test func calendarRepeatedMidnight() async throws { try await Scenarios.repeatedMidnight() }
@Test func calendarProxyRetry() async throws { try await Scenarios.proxyRetry() }
@Test func calendarClockRollback() async throws { try await Scenarios.clockRollback() }
