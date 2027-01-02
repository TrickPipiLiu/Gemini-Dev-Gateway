import CoreGraphics
import Foundation

public struct PopoverSectionBudgets: Equatable, Sendable {
    public let bgJobsMax: CGFloat
    public let activityMax: CGFloat
    public let middleBodyMax: CGFloat

    public init(bgJobsMax: CGFloat, activityMax: CGFloat, middleBodyMax: CGFloat = 644) {
        self.bgJobsMax = bgJobsMax
        self.activityMax = activityMax
        self.middleBodyMax = middleBodyMax
    }
}

/// Pure layout metrics and frame math for the menu bar popover panel.
/// Kept in GDGMenuBarCore so boundary cases can be unit-tested deterministically.
public enum PopoverLayoutMetrics {
    public static let popoverWidth: CGFloat = 392
    public static let maxActivityScrollHeight: CGFloat = 220
    public static let minActivityScrollHeight: CGFloat = 28
    public static let maxBGJobsScrollHeight: CGFloat = 180
    public static let maxBGJobsExpandedScrollHeight: CGFloat = 240
    public static let minBGJobsScrollHeight: CGFloat = 40
    public static let maxLogScrollHeight: CGFloat = 120
    public static let minLogScrollHeight: CGFloat = 28
    public static let pinnedOuterChromeHeight: CGFloat = 156
    public static let screenVerticalMargin: CGFloat = 48
    public static let defaultMaxWindowHeight: CGFloat = 800

    /// Computes safe scroll height ceilings for the middle scrollable body, background jobs, and recent activity
    /// sections so that even under high concurrency (up to 13 jobs) and extra top banners on compact screens,
    /// the pinned Kill Switch and Footer remain 100% visible inside `maxWindowHeight`.
    public static func sectionBudgets(
        screenVisibleHeight: CGFloat?,
        hasBGJobs: Bool,
        hasExpandedLog: Bool,
        extraBannerCount: Int
    ) -> PopoverSectionBudgets {
        let ceiling = maxWindowHeight(screenVisibleHeight: screenVisibleHeight)
        let middleBodyMax = max(84, floor(ceiling - pinnedOuterChromeHeight))
        let banners = CGFloat(max(0, extraBannerCount))
        let fixedChrome: CGFloat = 390 + (hasBGJobs ? 36 : 0) + banners * 52
        let rawAvailable = max(0, ceiling - fixedChrome)

        guard hasBGJobs else {
            let activity = rawAvailable >= minActivityScrollHeight
                ? min(maxActivityScrollHeight, rawAvailable)
                : minActivityScrollHeight
            return PopoverSectionBudgets(
                bgJobsMax: 0,
                activityMax: floor(activity),
                middleBodyMax: middleBodyMax
            )
        }

        let bgCap = hasExpandedLog ? maxBGJobsExpandedScrollHeight : maxBGJobsScrollHeight
        if rawAvailable >= bgCap + maxActivityScrollHeight {
            return PopoverSectionBudgets(
                bgJobsMax: bgCap,
                activityMax: maxActivityScrollHeight,
                middleBodyMax: middleBodyMax
            )
        }

        let minCombined = minBGJobsScrollHeight + minActivityScrollHeight
        if rawAvailable >= minCombined {
            let activity = max(minActivityScrollHeight, min(maxActivityScrollHeight, floor(rawAvailable * 0.42)))
            let bg = max(minBGJobsScrollHeight, min(bgCap, floor(rawAvailable - activity)))
            let finalActivity = max(minActivityScrollHeight, min(maxActivityScrollHeight, floor(rawAvailable - bg)))
            return PopoverSectionBudgets(
                bgJobsMax: bg,
                activityMax: finalActivity,
                middleBodyMax: middleBodyMax
            )
        }

        // Ultra-compact screen + many stacked banners: keep inner lists usable (>= 1 row) while
        // the outer middle ScrollView clamps strictly to `middleBodyMax` so pinned Kill Switch & Footer never clip.
        return PopoverSectionBudgets(
            bgJobsMax: minBGJobsScrollHeight,
            activityMax: minActivityScrollHeight,
            middleBodyMax: middleBodyMax
        )
    }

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
