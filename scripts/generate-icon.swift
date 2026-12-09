#!/usr/bin/env swift
import AppKit
import CoreGraphics
import Foundation
import ImageIO
import UniformTypeIdentifiers

// MARK: - Helpers

/// Apple macOS HIG app icon shape (824x824 with 22.37% corner radius = ~184.3px).
func makeSquirclePath(in rect: CGRect) -> CGPath {
    let radius = rect.width * 0.2237
    return CGPath(roundedRect: rect, cornerWidth: radius, cornerHeight: radius, transform: nil)
}

/// Shield path in normalized 1024x1024 coordinates (CoreGraphics origin at bottom-left).
func makeShieldPath(scale: CGFloat = 1.0, yOffset: CGFloat = 0.0) -> CGPath {
    let cx: CGFloat = 512.0
    let cy: CGFloat = 512.0 + yOffset

    func pt(_ dx: CGFloat, _ dy: CGFloat) -> CGPoint {
        CGPoint(x: cx + dx * scale, y: cy + dy * scale)
    }

    let p = CGMutablePath()
    // Top center peak
    p.move(to: pt(0, 290))
    // Top right shoulder curve
    p.addCurve(to: pt(238, 198), control1: pt(68, 250), control2: pt(158, 214))
    // Right flank down to bottom tip
    p.addCurve(to: pt(0, -296), control1: pt(246, -18), control2: pt(164, -206))
    // Bottom tip up left flank
    p.addCurve(to: pt(-238, 198), control1: pt(-164, -206), control2: pt(-246, -18))
    // Top left shoulder back to peak
    p.addCurve(to: pt(0, 290), control1: pt(-158, 214), control2: pt(-68, 250))
    p.closeSubpath()
    return p
}

/// Four-point concave Gemini spark centered at (cx, cy).
func makeSparkPath(cx: CGFloat, cy: CGFloat, radius: CGFloat, pinch: CGFloat = 0.24) -> CGPath {
    let p = CGMutablePath()
    let r = radius
    let k = radius * pinch
    p.move(to: CGPoint(x: cx, y: cy + r))
    p.addQuadCurve(to: CGPoint(x: cx + r, y: cy), control: CGPoint(x: cx + k, y: cy + k))
    p.addQuadCurve(to: CGPoint(x: cx, y: cy - r), control: CGPoint(x: cx + k, y: cy - k))
    p.addQuadCurve(to: CGPoint(x: cx - r, y: cy), control: CGPoint(x: cx - k, y: cy - k))
    p.addQuadCurve(to: CGPoint(x: cx, y: cy + r), control: CGPoint(x: cx - k, y: cy + k))
    p.closeSubpath()
    return p
}

func color(_ r: CGFloat, _ g: CGFloat, _ b: CGFloat, _ a: CGFloat = 1.0) -> CGColor {
    CGColor(srgbRed: r / 255.0, green: g / 255.0, blue: b / 255.0, alpha: a)
}

func renderIcon(pixelSize: Int) -> CGImage {
    let colorSpace = CGColorSpace(name: CGColorSpace.sRGB)!
    let ctx = CGContext(
        data: nil,
        width: pixelSize,
        height: pixelSize,
        bitsPerComponent: 8,
        bytesPerRow: 0,
        space: colorSpace,
        bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
    )!

    ctx.interpolationQuality = .high
    ctx.setAllowsAntialiasing(true)
    ctx.setShouldAntialias(true)

    let scaleFactor = CGFloat(pixelSize) / 1024.0
    ctx.scaleBy(x: scaleFactor, y: scaleFactor)

    // 1. Apple macOS Big Sur / Sequoia squircle canvas (824x824 centered in 1024x1024)
    let squircleRect = CGRect(x: 100, y: 100, width: 824, height: 824)
    let squircle = makeSquirclePath(in: squircleRect)

    // Outer ambient shadow
    ctx.saveGState()
    ctx.setShadow(offset: CGSize(width: 0, height: -14), blur: 28, color: color(0, 0, 0, 0.45))
    ctx.addPath(squircle)
    ctx.setFillColor(color(11, 17, 32))
    ctx.fillPath()
    ctx.restoreGState()

    // Clip to squircle for background & inner lighting
    ctx.saveGState()
    ctx.addPath(squircle)
    ctx.clip()

    // Background deep midnight navy -> indigo radial gradient
    let bgGradient = CGGradient(
        colorsSpace: colorSpace,
        colors: [
            color(30, 39, 86),
            color(15, 23, 48),
            color(8, 12, 26),
        ] as CFArray,
        locations: [0.0, 0.52, 1.0]
    )!
    ctx.drawRadialGradient(
        bgGradient,
        startCenter: CGPoint(x: 512, y: 630),
        startRadius: 20,
        endCenter: CGPoint(x: 512, y: 512),
        endRadius: 560,
        options: [.drawsAfterEndLocation]
    )

    // Subtle cyan/violet nebula bloom behind the shield
    let haloGradient = CGGradient(
        colorsSpace: colorSpace,
        colors: [
            color(56, 189, 248, 0.24),
            color(129, 140, 248, 0.12),
            color(56, 189, 248, 0.0),
        ] as CFArray,
        locations: [0.0, 0.48, 1.0]
    )!
    ctx.drawRadialGradient(
        haloGradient,
        startCenter: CGPoint(x: 512, y: 500),
        startRadius: 10,
        endCenter: CGPoint(x: 512, y: 500),
        endRadius: 360,
        options: []
    )

    // 2. Outer Brushed Titanium Shield
    let outerShield = makeShieldPath(scale: 1.0, yOffset: -4)

    ctx.saveGState()
    ctx.setShadow(offset: CGSize(width: 0, height: -18), blur: 36, color: color(2, 6, 20, 0.72))
    ctx.addPath(outerShield)
    ctx.setFillColor(color(148, 163, 184))
    ctx.fillPath()
    ctx.restoreGState()

    // Metallic titanium linear gradient fill for outer shield bezel
    ctx.saveGState()
    ctx.addPath(outerShield)
    ctx.clip()
    let metalGradient = CGGradient(
        colorsSpace: colorSpace,
        colors: [
            color(248, 250, 252),
            color(203, 213, 225),
            color(115, 130, 152),
            color(176, 190, 208),
            color(94, 108, 130),
        ] as CFArray,
        locations: [0.0, 0.28, 0.56, 0.80, 1.0]
    )!
    ctx.drawLinearGradient(
        metalGradient,
        start: CGPoint(x: 280, y: 800),
        end: CGPoint(x: 740, y: 220),
        options: [.drawsBeforeStartLocation, .drawsAfterEndLocation]
    )

    // Subtle right-half facet shading for 3D bevel depth
    ctx.setFillColor(color(15, 23, 42, 0.16))
    ctx.fill(CGRect(x: 512, y: 180, width: 320, height: 660))
    ctx.restoreGState()

    // 3. Inner Frosted Sapphire Glass Shield
    let innerShield = makeShieldPath(scale: 0.855, yOffset: -4)

    ctx.saveGState()
    ctx.addPath(innerShield)
    ctx.clip()

    let glassGradient = CGGradient(
        colorsSpace: colorSpace,
        colors: [
            color(42, 62, 108),
            color(21, 32, 64),
            color(11, 18, 38),
        ] as CFArray,
        locations: [0.0, 0.55, 1.0]
    )!
    ctx.drawLinearGradient(
        glassGradient,
        start: CGPoint(x: 512, y: 760),
        end: CGPoint(x: 512, y: 250),
        options: [.drawsBeforeStartLocation, .drawsAfterEndLocation]
    )

    // Upper-left diagonal glass sheen
    let sheen = CGMutablePath()
    sheen.move(to: CGPoint(x: 260, y: 780))
    sheen.addLine(to: CGPoint(x: 610, y: 780))
    sheen.addLine(to: CGPoint(x: 340, y: 380))
    sheen.addLine(to: CGPoint(x: 240, y: 480))
    sheen.closeSubpath()
    ctx.saveGState()
    ctx.addPath(sheen)
    ctx.clip()
    let sheenGrad = CGGradient(
        colorsSpace: colorSpace,
        colors: [
            color(255, 255, 255, 0.22),
            color(186, 230, 253, 0.08),
            color(255, 255, 255, 0.0),
        ] as CFArray,
        locations: [0.0, 0.55, 1.0]
    )!
    ctx.drawLinearGradient(
        sheenGrad,
        start: CGPoint(x: 320, y: 760),
        end: CGPoint(x: 500, y: 420),
        options: []
    )
    ctx.restoreGState()

    // 4. Gateway Arch / Dual-Lane Bridge Motif inside shield
    let archPath = CGMutablePath()
    archPath.move(to: CGPoint(x: 356, y: 326))
    archPath.addCurve(
        to: CGPoint(x: 512, y: 632),
        control1: CGPoint(x: 376, y: 472),
        control2: CGPoint(x: 438, y: 576)
    )
    archPath.addCurve(
        to: CGPoint(x: 668, y: 326),
        control1: CGPoint(x: 586, y: 576),
        control2: CGPoint(x: 648, y: 472)
    )

    // Subtle dark recessed interior under arch
    let archFill = archPath.mutableCopy()!
    archFill.addLine(to: CGPoint(x: 512, y: 220))
    archFill.closeSubpath()
    ctx.saveGState()
    ctx.addPath(archFill)
    ctx.setFillColor(color(7, 12, 28, 0.55))
    ctx.fillPath()
    ctx.restoreGState()

    // Lower chevron bridge detail
    let chevron = CGMutablePath()
    chevron.move(to: CGPoint(x: 410, y: 368))
    chevron.addLine(to: CGPoint(x: 468, y: 416))
    chevron.addLine(to: CGPoint(x: 512, y: 374))
    chevron.addLine(to: CGPoint(x: 556, y: 416))
    chevron.addLine(to: CGPoint(x: 614, y: 368))
    ctx.saveGState()
    ctx.addPath(chevron)
    ctx.setStrokeColor(color(125, 211, 252, 0.42))
    ctx.setLineWidth(12)
    ctx.setLineCap(.round)
    ctx.setLineJoin(.round)
    ctx.strokePath()
    ctx.restoreGState()

    // Metallic gateway arch stroke
    ctx.saveGState()
    ctx.setShadow(offset: CGSize(width: 0, height: -4), blur: 14, color: color(0, 0, 0, 0.55))
    ctx.addPath(archPath)
    ctx.setLineWidth(28)
    ctx.setLineCap(.round)
    ctx.setLineJoin(.round)
    ctx.replacePathWithStrokedPath()
    ctx.clip()
    let archGrad = CGGradient(
        colorsSpace: colorSpace,
        colors: [
            color(241, 245, 249),
            color(186, 230, 253),
            color(148, 163, 184),
        ] as CFArray,
        locations: [0.0, 0.45, 1.0]
    )!
    ctx.drawLinearGradient(
        archGrad,
        start: CGPoint(x: 512, y: 650),
        end: CGPoint(x: 512, y: 320),
        options: [.drawsBeforeStartLocation, .drawsAfterEndLocation]
    )
    ctx.restoreGState()

    // Inner glass cyan accent rim
    ctx.addPath(innerShield)
    ctx.setStrokeColor(color(125, 211, 252, 0.55))
    ctx.setLineWidth(5)
    ctx.strokePath()

    ctx.restoreGState() // end innerShield clip

    // 5. Luminous Gemini 4-Point Spark at Gateway Core
    let sparkCX: CGFloat = 512
    let sparkCY: CGFloat = 492

    // Outer cyan-violet glow
    let sparkBloom = CGGradient(
        colorsSpace: colorSpace,
        colors: [
            color(125, 211, 252, 0.85),
            color(129, 140, 248, 0.42),
            color(99, 102, 241, 0.0),
        ] as CFArray,
        locations: [0.0, 0.45, 1.0]
    )!
    ctx.drawRadialGradient(
        sparkBloom,
        startCenter: CGPoint(x: sparkCX, y: sparkCY),
        startRadius: 4,
        endCenter: CGPoint(x: sparkCX, y: sparkCY),
        endRadius: 128,
        options: []
    )

    // Outer spark silhouette (cyan -> indigo gradient)
    let sparkOuter = makeSparkPath(cx: sparkCX, cy: sparkCY, radius: 92, pinch: 0.22)
    ctx.saveGState()
    ctx.setShadow(offset: .zero, blur: 24, color: color(56, 189, 248, 0.9))
    ctx.addPath(sparkOuter)
    ctx.clip()
    let sparkGrad = CGGradient(
        colorsSpace: colorSpace,
        colors: [
            color(224, 242, 254),
            color(56, 189, 248),
            color(129, 140, 248),
        ] as CFArray,
        locations: [0.0, 0.52, 1.0]
    )!
    ctx.drawLinearGradient(
        sparkGrad,
        start: CGPoint(x: sparkCX - 70, y: sparkCY + 70),
        end: CGPoint(x: sparkCX + 70, y: sparkCY - 70),
        options: [.drawsBeforeStartLocation, .drawsAfterEndLocation]
    )
    ctx.restoreGState()

    // Crisp bright core spark
    let sparkInner = makeSparkPath(cx: sparkCX, cy: sparkCY, radius: 52, pinch: 0.26)
    ctx.saveGState()
    ctx.addPath(sparkInner)
    ctx.setFillColor(color(255, 255, 255, 0.96))
    ctx.fillPath()
    ctx.restoreGState()

    // 6. Subtle macOS Squircle Inner Edge Highlight
    ctx.saveGState()
    ctx.addPath(squircle)
    ctx.setLineWidth(4)
    ctx.replacePathWithStrokedPath()
    ctx.clip()
    let rimGrad = CGGradient(
        colorsSpace: colorSpace,
        colors: [
            color(255, 255, 255, 0.28),
            color(148, 163, 184, 0.10),
            color(255, 255, 255, 0.04),
        ] as CFArray,
        locations: [0.0, 0.5, 1.0]
    )!
    ctx.drawLinearGradient(
        rimGrad,
        start: CGPoint(x: 512, y: 924),
        end: CGPoint(x: 512, y: 100),
        options: []
    )
    ctx.restoreGState()

    ctx.restoreGState() // end squircle clip

    return ctx.makeImage()!
}

func pngData(_ image: CGImage, dpi: Double = 72.0) throws -> Data {
    let data = NSMutableData()
    guard let dest = CGImageDestinationCreateWithData(data as CFMutableData, UTType.png.identifier as CFString, 1, nil) else {
        throw NSError(domain: "GDGIcon", code: 1, userInfo: [NSLocalizedDescriptionKey: "Failed to create PNG destination"])
    }
    let props: [CFString: Any] = [
        kCGImagePropertyDPIWidth: dpi,
        kCGImagePropertyDPIHeight: dpi,
    ]
    CGImageDestinationAddImage(dest, image, props as CFDictionary)
    guard CGImageDestinationFinalize(dest) else {
        throw NSError(domain: "GDGIcon", code: 2, userInfo: [NSLocalizedDescriptionKey: "Failed to encode PNG"])
    }
    return data as Data
}

func appendUInt32BE(_ data: inout Data, _ value: UInt32) {
    var be = value.bigEndian
    withUnsafeBytes(of: &be) { data.append(contentsOf: $0) }
}

func writeICNS(entries: [(String, Data)], to url: URL) throws {
    var body = Data()
    for (fourCC, payload) in entries {
        precondition(fourCC.utf8.count == 4)
        body.append(contentsOf: fourCC.utf8)
        appendUInt32BE(&body, UInt32(8 + payload.count))
        body.append(payload)
    }
    var file = Data()
    file.append(contentsOf: "icns".utf8)
    appendUInt32BE(&file, UInt32(8 + body.count))
    file.append(body)
    try file.write(to: url)
}

// MARK: - Main

let args = CommandLine.arguments
let outDir = args.count > 1 ? URL(fileURLWithPath: args[1]) : URL(fileURLWithPath: FileManager.default.currentDirectoryPath)
let icnsURL = outDir.appendingPathComponent("AppIcon.icns")
let pngPreviewURL = outDir.appendingPathComponent("AppIcon.png")

try FileManager.default.createDirectory(at: outDir, withIntermediateDirectories: true)

// Standard modern macOS ICNS PNG icon types covering 16pt..512pt at 1x and 2x Retina
let icnsSpecs: [(String, Int, Double)] = [
    ("icp4", 16, 72.0),   // 16x16 @1x
    ("ic11", 32, 144.0),  // 16x16 @2x
    ("icp5", 32, 72.0),   // 32x32 @1x
    ("ic12", 64, 144.0),  // 32x32 @2x
    ("icp6", 64, 72.0),   // 64x64 @1x
    ("ic07", 128, 72.0),  // 128x128 @1x
    ("ic13", 256, 144.0), // 128x128 @2x
    ("ic08", 256, 72.0),  // 256x256 @1x
    ("ic14", 512, 144.0), // 256x256 @2x
    ("ic09", 512, 72.0),  // 512x512 @1x
    ("ic10", 1024, 144.0),// 512x512 @2x
]

var entries: [(String, Data)] = []
var previewData: Data?
for (fourCC, px, dpi) in icnsSpecs {
    let img = renderIcon(pixelSize: px)
    let data = try pngData(img, dpi: dpi)
    entries.append((fourCC, data))
    if px == 1024 {
        previewData = data
    }
}

try writeICNS(entries: entries, to: icnsURL)
if let previewData {
    try previewData.write(to: pngPreviewURL)
}
print("Generated \(icnsURL.path) and \(pngPreviewURL.path)")
