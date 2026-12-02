// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "DeskPeerCore",
    platforms: [
        .iOS(.v16),
        .macOS(.v14),
    ],
    products: [
        .library(
            name: "DeskPeerCore",
            targets: ["DeskPeerCore"]
        ),
        .executable(
            name: "DeskPeerCoreVerify",
            targets: ["DeskPeerCoreVerify"]
        ),
    ],
    targets: [
        .target(
            name: "DeskPeerCore",
            path: "Sources/DeskPeerCore"
        ),
        .executableTarget(
            name: "DeskPeerCoreVerify",
            dependencies: ["DeskPeerCore"],
            path: "Sources/DeskPeerCoreVerify"
        ),
        .testTarget(
            name: "DeskPeerCoreTests",
            dependencies: ["DeskPeerCore"],
            path: "Tests/DeskPeerCoreTests"
        ),
    ]
)
