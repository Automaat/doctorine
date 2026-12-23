import Testing

@Test func calendarAuthorization() async throws { try await Scenarios.authorization() }
@Test func calendarProviderToUI() async throws { try await Scenarios.providerToUI() }
@Test func calendarSnapshots() async throws { try await Scenarios.snapshots() }
@Test func calendarRetry() async throws { try await Scenarios.retry() }
@Test func calendarConflictRecovery() async throws { try await Scenarios.conflictRecovery() }
@Test func calendarTimeoutRecovery() async throws { try await Scenarios.timeoutRecovery() }
@Test func calendarCursorCorrections() async throws { try await Scenarios.cursorCorrections() }
@Test func calendarPairingMismatch() async throws { try await Scenarios.pairingMismatch() }
