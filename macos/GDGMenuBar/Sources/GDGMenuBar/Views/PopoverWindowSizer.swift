import AppKit
import SwiftUI
import GDGMenuBarCore

/// Synchronizes the backing MenuBarExtra NSWindow/NSPanel height with the measured
/// SwiftUI content height so the panel shrinks and grows tightly with zero top/bottom blank space.
struct PopoverWindowSizer: NSViewRepresentable {
    let width: CGFloat
    let contentHeight: CGFloat
    var onScreenHeightChange: ((CGFloat) -> Void)? = nil

    func makeNSView(context: Context) -> WindowSizingHelperView {
        let view = WindowSizingHelperView()
        view.update(width: width, contentHeight: contentHeight, onScreenHeightChange: onScreenHeightChange)
        return view
    }

    func updateNSView(_ nsView: WindowSizingHelperView, context: Context) {
        nsView.update(width: width, contentHeight: contentHeight, onScreenHeightChange: onScreenHeightChange)
    }
}

final class WindowSizingHelperView: NSView {
    private var targetWidth: CGFloat = PopoverLayoutMetrics.popoverWidth
    private var targetContentHeight: CGFloat = 0
    private var lastAppliedFrameSize: CGSize = .zero
    private var lastReportedScreenHeight: CGFloat = 0
    private var onScreenHeightChange: ((CGFloat) -> Void)?
    private var keyWindowObserver: NSObjectProtocol?
    private weak var observedWindow: NSWindow?

    deinit {
        if let observer = keyWindowObserver {
            NotificationCenter.default.removeObserver(observer)
        }
    }

    override func viewDidMoveToWindow() {
        super.viewDidMoveToWindow()
        attachObserverIfNeeded()
        lastAppliedFrameSize = .zero
        scheduleSync()
    }

    func update(width: CGFloat, contentHeight: CGFloat, onScreenHeightChange: ((CGFloat) -> Void)?) {
        self.onScreenHeightChange = onScreenHeightChange
        let widthChanged = abs(targetWidth - width) > 0.5
        let heightChanged = abs(targetContentHeight - contentHeight) > 0.5
        targetWidth = width
        targetContentHeight = contentHeight
        if widthChanged || heightChanged {
            scheduleSync()
        }
    }

    private func attachObserverIfNeeded() {
        if observedWindow === window {
            return
        }
        if let observer = keyWindowObserver {
            NotificationCenter.default.removeObserver(observer)
            keyWindowObserver = nil
        }
        observedWindow = window
        guard let window else { return }
        keyWindowObserver = NotificationCenter.default.addObserver(
            forName: NSWindow.didBecomeKeyNotification,
            object: window,
            queue: .main
        ) { [weak self] _ in
            self?.lastAppliedFrameSize = .zero
            self?.scheduleSync()
        }
    }

    private func scheduleSync() {
        DispatchQueue.main.async { [weak self] in
            self?.applyWindowSizeIfNeeded()
        }
    }

    private func applyWindowSizeIfNeeded() {
        guard let window = self.window else { return }
        let visibleFrame = window.screen?.visibleFrame ?? NSScreen.main?.visibleFrame
        if let screenH = visibleFrame?.height, screenH > 0, abs(lastReportedScreenHeight - screenH) > 1 {
            lastReportedScreenHeight = screenH
            onScreenHeightChange?(screenH)
        }
        guard let clampedHeight = PopoverLayoutMetrics.targetWindowHeight(
            contentHeight: targetContentHeight,
            screenVisibleHeight: visibleFrame?.height
        ) else {
            return
        }

        let desiredContentSize = NSSize(width: targetWidth, height: clampedHeight)
        let desiredFrameSize = window.frameRect(
            forContentRect: NSRect(origin: .zero, size: desiredContentSize)
        ).size

        let currentFrame = window.frame
        let needsResize =
            abs(currentFrame.height - desiredFrameSize.height) > 0.5 ||
            abs(currentFrame.width - desiredFrameSize.width) > 0.5 ||
            abs(lastAppliedFrameSize.height - desiredFrameSize.height) > 0.5

        guard needsResize else { return }
        lastAppliedFrameSize = desiredFrameSize

        window.contentMinSize = desiredContentSize
        window.contentMaxSize = desiredContentSize

        let newFrame = PopoverLayoutMetrics.topAnchoredFrame(
            currentFrame: currentFrame,
            targetSize: desiredFrameSize,
            visibleFrame: visibleFrame
        )
        window.setFrame(newFrame, display: true, animate: false)
    }
}
