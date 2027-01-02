import AppKit
import CoreGraphics
import Foundation

/// Renders crisp 18pt (@2x) macOS monochrome template icons for the top menu bar
/// matching the Gemini Dev Gateway shield + four-point star visual identity.
enum MenuBarIconRenderer {
    static func icon(connected: Bool, mode: GatewayMode, hasUnreadAlerts: Bool = false) -> NSImage {
        let size = NSSize(width: 18, height: 18)
        let image = NSImage(size: size, flipped: false) { rect in
            guard let ctx = NSGraphicsContext.current?.cgContext else { return false }
            ctx.setAllowsAntialiasing(true)
            ctx.setShouldAntialias(true)

            let alpha: CGFloat = connected ? 1.0 : 0.45
            let fg = NSColor.black.withAlphaComponent(alpha).cgColor
            ctx.setStrokeColor(fg)
            ctx.setFillColor(fg)

            // 1. Shield outline (centered in 18x18pt)
            let shield = CGMutablePath()
            shield.move(to: CGPoint(x: 9.0, y: 16.4))
            shield.addCurve(to: CGPoint(x: 15.2, y: 13.7), control1: CGPoint(x: 10.9, y: 15.3), control2: CGPoint(x: 13.2, y: 14.3))
            shield.addCurve(to: CGPoint(x: 9.0, y: 1.8), control1: CGPoint(x: 15.3, y: 8.1), control2: CGPoint(x: 13.3, y: 3.6))
            shield.addCurve(to: CGPoint(x: 2.8, y: 13.7), control1: CGPoint(x: 4.7, y: 3.6), control2: CGPoint(x: 2.7, y: 8.1))
            shield.addCurve(to: CGPoint(x: 9.0, y: 16.4), control1: CGPoint(x: 4.8, y: 14.3), control2: CGPoint(x: 7.1, y: 15.3))
            shield.closeSubpath()

            ctx.setLineWidth(1.45)
            ctx.setLineJoin(.round)
            ctx.setLineCap(.round)
            ctx.addPath(shield)
            ctx.strokePath()

            // 2. Four-point Gemini star spark centered inside shield
            let cx: CGFloat = 9.0
            let cy: CGFloat = 9.4
            let r: CGFloat = 3.5
            let k: CGFloat = r * 0.24
            let spark = CGMutablePath()
            spark.move(to: CGPoint(x: cx, y: cy + r))
            spark.addQuadCurve(to: CGPoint(x: cx + r, y: cy), control: CGPoint(x: cx + k, y: cy + k))
            spark.addQuadCurve(to: CGPoint(x: cx, y: cy - r), control: CGPoint(x: cx + k, y: cy - k))
            spark.addQuadCurve(to: CGPoint(x: cx - r, y: cy), control: CGPoint(x: cx - k, y: cy - k))
            spark.addQuadCurve(to: CGPoint(x: cx, y: cy + r), control: CGPoint(x: cx - k, y: cy + k))
            spark.closeSubpath()
            ctx.addPath(spark)
            ctx.fillPath()

            // 3. Subtle state badge
            if !connected {
                ctx.setStrokeColor(NSColor.black.cgColor)
                ctx.setLineWidth(1.5)
                ctx.move(to: CGPoint(x: 3.0, y: 3.0))
                ctx.addLine(to: CGPoint(x: 15.0, y: 15.0))
                ctx.strokePath()
            } else if mode == .reviewAll {
                // Bottom-right solid attention dot
                ctx.fillEllipse(in: CGRect(x: 13.0, y: 1.5, width: 4.0, height: 4.0))
            } else if mode == .readOnly {
                // Bottom-right mini lock silhouette
                ctx.fill(CGRect(x: 12.6, y: 1.4, width: 4.4, height: 3.2))
                ctx.setLineWidth(1.1)
                ctx.addArc(center: CGPoint(x: 14.8, y: 4.6), radius: 1.3, startAngle: 0, endAngle: .pi, clockwise: false)
                ctx.strokePath()
            } else if mode == .turbo {
                // Bottom-right crisp mini lightning bolt badge
                let bolt = CGMutablePath()
                bolt.move(to: CGPoint(x: 15.6, y: 7.4))
                bolt.addLine(to: CGPoint(x: 12.8, y: 3.9))
                bolt.addLine(to: CGPoint(x: 14.6, y: 3.9))
                bolt.addLine(to: CGPoint(x: 13.7, y: 1.1))
                bolt.addLine(to: CGPoint(x: 16.9, y: 4.7))
                bolt.addLine(to: CGPoint(x: 15.0, y: 4.7))
                bolt.closeSubpath()
                ctx.addPath(bolt)
                ctx.fillPath()
            }

            // 4. Unread HARD_DENY alert indicator (top-right, cleanly separated from bottom-right mode badge)
            if connected && hasUnreadAlerts {
                ctx.setFillColor(NSColor.black.cgColor)
                ctx.fillEllipse(in: CGRect(x: 13.0, y: 13.0, width: 4.2, height: 4.2))
            }
            return true
        }
        image.isTemplate = true
        return image
    }
}
