package struct Batch: Codable, Sendable {
  enum CodingKeys: String, CodingKey {
    case accountID = "account_id"
    case cursor, aggregates
  }

  package struct Aggregate: Codable, Sendable {
    enum CodingKeys: String, CodingKey {
      case offsetMinutes = "offset_minutes"
      case family, day, revision, coverage, values
    }

    package let family: String
    package let day: String
    package let offsetMinutes: Int
    package let revision: Int
    package let coverage: String
    package let values: [String: Int]

    package init(
      family: String, day: String, offsetMinutes: Int, revision: Int,
      coverage: String, values: [String: Int]
    ) {
      self.family = family
      self.day = day
      self.offsetMinutes = offsetMinutes
      self.revision = revision
      self.coverage = coverage
      self.values = values
    }
  }

  package let accountID: Int
  package let cursor: Int
  package let aggregates: [Aggregate]

  package init(accountID: Int, cursor: Int, aggregates: [Aggregate]) {
    self.accountID = accountID
    self.cursor = cursor
    self.aggregates = aggregates
  }
}
