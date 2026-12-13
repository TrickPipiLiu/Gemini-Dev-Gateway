// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "GDGMenuBar",
    platforms: [
        .macOS(.v13)
    ],
    products: [
        .executable(name: "GDGMenuBar", targets: ["GDGMenuBar"]),
        .library(name: "GDGMenuBarCore", targets: ["GDGMenuBarCore"])
    ],
    targets: [
        .target(
            name: "GDGMenuBarCore",
            path: "Sources/GDGMenuBarCore"
        ),
        .executableTarget(
            name: "GDGMenuBar",
            dependencies: ["GDGMenuBarCore"],
            path: "Sources/GDGMenuBar"
        ),
        .testTarget(
            name: "GDGMenuBarTests",
            dependencies: ["GDGMenuBarCore"],
            path: "Tests/GDGMenuBarTests"
        )
    ]
)
