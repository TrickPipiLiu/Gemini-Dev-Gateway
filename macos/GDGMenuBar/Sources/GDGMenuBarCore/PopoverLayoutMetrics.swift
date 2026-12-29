import CoreGraphics
import Foundation

/// Pure layout metrics and frame math for the menu bar popover panel.
/// Kept in GDGMenuBarCore so boundary cases can be unit-tested deterministically.
public enum PopoverLayoutMetrics {
    public static let popoverWidth: CGFloat = 392
    public static let maxActivityScrollHeight: CGFloat = 220
    public static let minActivityScrollHeight: CGFloat = 28
    public static let maxLogScrollHeight: CGFloat = 120
    public static let minLogScrollHeight: CGFloat = 28
    public static let screenVerticalMargin: CGFloat = 48
    public static let defaultMaxWindowHeight: CGFloat = 800

    /// Clamps a measured scrollable content height so short content hugs tightly
    /// without dead blank space while long content scrolls within `maxHeight`.
    public static func clampedScrollHeight(
        contentHeight: CGFloat,
        maxHeight: CGFloat,
        minHeight: CGFloat = 0
    ) -> CGFloat {
        let safeMax = max(0, maxHeight.isFinite ? maxHeight : 0)
        let safeMin = min(safeMax, max(0, minHeight.isFinite ? minHeight : 0))
        guard contentHeight.isFinite, contentHeight > 0 else {
            return safeMin
        }
        return min(max(ceil(contentHeight), safeMin), safeMax)
    }

    /// Maximum popover height permitted on the active screen.
    public static func maxWindowHeight(screenVisibleHeight: CGFloat?) -> CGFloat {
        guard let screenHeight = screenVisibleHeight, screenHeight.isFinite, screenHeight > 200 else {
            return defaultMaxWindowHeight
        }
        return max(240, floor(screenHeight - screenVerticalMargin))
    }

    /// Computes the exact target window content height for the measured SwiftUI root height,
    /// returning `nil` if the measured height is not yet valid (e.g. initial zero pass).
    public static func targetWindowHeight(
        contentHeight: CGFloat,
        screenVisibleHeight: CGFloat?
    ) -> CGFloat? {
        guard contentHeight.isFinite, contentHeight > 1 else {
            return nil
        }
        let ceiling = maxWindowHeight(screenVisibleHeight: screenVisibleHeight)
        return min(ceil(contentHeight), ceiling)
    }

    /// Computes a resized window frame anchored to the current top edge (`maxY`)
    /// so the menu bar popover grows/shrinks downward without detaching from the menu bar.
    public static func topAnchoredFrame(
        currentFrame: CGRect,
        targetSize: CGSize,
        visibleFrame: CGRect?
    ) -> CGRect {
        var newY = currentFrame.maxY - targetSize.height
        if let visible = visibleFrame, visible.height.isFinite, visible.height > 0 {
            let minAllowedY = visible.minY + 8
            if newY < minAllowedY {
                newY = minAllowedY
            }
        }
        return CGRect(
            x: currentFrame.origin.x,
            y: newY,
            width: targetSize.width,
            height: targetSize.height
        )
    }
}
