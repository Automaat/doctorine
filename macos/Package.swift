// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "DoctorineWork",
    platforms: [.macOS(.v14)],
    targets: [
        .target(name: "DoctorineSync"),
        .executableTarget(name: "DoctorineWork", dependencies: ["DoctorineSync"]),
        .testTarget(name: "DoctorineWorkTests", dependencies: ["DoctorineWork", "DoctorineSync"]),
        .executableTarget(name: "DoctorineCalendar", dependencies: ["DoctorineSync"]),
        .testTarget(name: "DoctorineCalendarTests", dependencies: ["DoctorineCalendar", "DoctorineSync"]),
        .executableTarget(name: "DoctorinePhotography", dependencies: ["DoctorineSync"]),
        .testTarget(name: "DoctorinePhotographyTests", dependencies: ["DoctorinePhotography", "DoctorineSync"]),
        .executableTarget(name: "DoctorineMusic", dependencies: ["DoctorineSync"]),
        .testTarget(name: "DoctorineMusicTests", dependencies: ["DoctorineMusic", "DoctorineSync"]),
        .executableTarget(name: "DoctorineMovies", dependencies: ["DoctorineSync"]),
        .testTarget(name: "DoctorineMoviesTests", dependencies: ["DoctorineMovies", "DoctorineSync"]),
    ]
)
