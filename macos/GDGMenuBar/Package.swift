// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "GDGMenuBar",
    platforms: [
        .macOS(.v13)
    ],
    products: [
        .executable(name: "GDGMenuBar", targets: ["GDGMenuBar"])
    ],
    targets: [
        .executableTarget(
            name: "GDGMenuBar",
            path: "Sources/GDGMenuBar"
        )
    ]
)
