// OWN DevKit for the Mac: a window, an icon in the menu bar, and the program
// inside the app that does the work (Contents/Helpers/devkit, the same Go
// program as on Windows; see cmd/devkit/main_darwin.go). The window shows
// that program's own page. Closing it leaves OWN DevKit in the menu bar, so
// backups keep their schedule; Quit ends it, and what it started (databases,
// sites, dev servers) keeps running, as on Windows. Only a kit on a drive
// takes that along, so the drive can be ejected.
import AppKit
import DiskArbitration
import UniformTypeIdentifiers
import WebKit

let appName = "OWN DevKit"
let env = ProcessInfo.processInfo.environment
let arguments = CommandLine.arguments
// Your home folder, as the kit's own program finds it.
let home = URL(fileURLWithPath: env["HOME"] ?? NSHomeDirectory())
// The kit's folder, found as kitFolder does (internal/stack/sys_darwin.go).
let kit: URL = {
    if let d = env["OWN_DEVKIT_HOME"] { return URL(fileURLWithPath: d) }
    let here = Bundle.main.bundleURL.deletingLastPathComponent()
    if FileManager.default.fileExists(atPath: here.appendingPathComponent("portable.txt").path) { return here }
    return home.appendingPathComponent(".own-devkit")
}()

// ------------------------------------------------------------------ the program that does the work

final class Helper {
    struct Event: Decodable {
        var event = "", url: String?, text: String?, on = false, backup = false, login = false, drive = false
    }

    var heard: (Event) -> Void = { _ in }
    var ended: () -> Void = {}
    private let process = Process(), input = Pipe(), output = Pipe()
    private var rest = Data()

    func start() throws {
        process.executableURL = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/devkit")
        var e = env
        e["OWN_DEVKIT_APP"] = Bundle.main.executablePath
        process.environment = e
        process.currentDirectoryURL = home
        process.standardInput = input
        process.standardOutput = output
        output.fileHandleForReading.readabilityHandler = { [weak self] h in
            let d = h.availableData
            if d.isEmpty { h.readabilityHandler = nil; return }
            DispatchQueue.main.async { self?.take(d) }
        }
        process.terminationHandler = { [weak self] _ in DispatchQueue.main.async { self?.ended() } }
        try process.run()
    }

    // Each line it says is one event.
    private func take(_ d: Data) {
        rest.append(d)
        while let i = rest.firstIndex(of: 10) {
            let line = rest[rest.startIndex..<i]
            rest = Data(rest[rest.index(after: i)...])
            if let e = try? JSONDecoder().decode(Event.self, from: line) { heard(e) }
        }
    }

    func ask(_ what: String) { try? input.fileHandleForWriting.write(contentsOf: Data((what + "\n").utf8)) }

    // stop closes its input, which ends it, and waits a moment for that; for
    // a kit on a drive, until everything that runs from there has stopped.
    func stop(within seconds: Double) {
        ended = {}
        try? input.fileHandleForWriting.close()
        let until = Date().addingTimeInterval(seconds)
        while process.isRunning && Date() < until { usleep(20_000) }
        if process.isRunning { process.terminate() }
    }
}

// ------------------------------------------------------------------ the app

func isDark(_ a: NSAppearance) -> Bool { a.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua }

final class App: NSObject, NSApplicationDelegate, NSWindowDelegate, NSMenuDelegate, WKNavigationDelegate, WKUIDelegate, WKDownloadDelegate {
    private let helper = Helper()
    private var page: URL?
    private var window: NSWindow?
    private var web: WKWebView?
    private var tray: NSStatusItem?
    private var told: NSPopover?
    private let state = NSMenuItem(title: "", action: nil, keyEquivalent: "")
    private var backup: NSMenuItem!, login: NSMenuItem!
    private var trayOn = true, look = "", wanted = !arguments.contains("--tray"), leaving = false
    private var saved: [ObjectIdentifier: URL] = [:]
    private var drive: URL?, disks: DASession? // the drive the kit is on, when it can be ejected

    func applicationDidFinishLaunching(_ n: Notification) {
        makeMenu()
        helper.heard = { [weak self] in self?.heard($0) }
        helper.ended = { [weak self] in self?.trouble("The part of OWN DevKit that does the work has stopped. Your services and projects keep running.") }
        do { try helper.start() } catch { trouble("OWN DevKit couldn't start: \(error.localizedDescription)") }
        if env["OWN_DEVKIT_TEST"] == "1" { Timer.scheduledTimer(withTimeInterval: 0.3, repeats: true) { [weak self] _ in self?.testCommand() } }
    }

    private func heard(_ e: Helper.Event) {
        switch e.event {
        case "ready":
            page = e.url.flatMap(URL.init(string:))
            if e.drive { followDrive() }
            showTray(e.on)
            if wanted || !e.on { show() } else { NSApp.setActivationPolicy(.accessory) }
        case "tray": showTray(e.on)
        case "look": look = e.text ?? ""; wear()
        case "status":
            state.title = e.text ?? ""
            state.isHidden = state.title.isEmpty
            backup.isEnabled = e.backup
            login.state = e.login ? .on : .off
        case "note": note()
        case "restart": restart()
        case "quit": drive == nil ? NSApp.terminate(nil) : eject()
        case "trouble": trouble(e.text ?? "OWN DevKit couldn't start.")
        default: break
        }
    }

    // Something went wrong: say so, then start again or leave.
    private func trouble(_ text: String) {
        guard !leaving else { return }
        leaving = true
        helper.ended = {}
        NSApp.setActivationPolicy(.regular)
        NSApp.activate(ignoringOtherApps: true)
        let a = NSAlert()
        a.messageText = appName
        a.informativeText = text
        a.addButton(withTitle: "Open it again")
        a.addButton(withTitle: "Quit")
        if a.runModal() == .alertFirstButtonReturn { restart() } else { NSApp.terminate(nil) }
    }

    // restart opens the app again once this one has quit: after an update,
    // that's the new one.
    private func restart() {
        leaving = true
        once("exec /usr/bin/open -n \"$0\"", Bundle.main.bundlePath)
        NSApp.terminate(nil)
    }

    // once has the Mac's shell do something when this process is gone.
    private func once(_ then: String, _ what: String) {
        let p = Process()
        p.executableURL = URL(fileURLWithPath: "/bin/sh")
        p.currentDirectoryURL = URL(fileURLWithPath: "/")
        p.arguments = ["-c", "while /bin/kill -0 \(getpid()) 2>/dev/null; do /bin/sleep 0.1; done; " + then, what]
        try? p.run()
    }

    func applicationWillTerminate(_ n: Notification) { goodbye() }

    // goodbye ends the helper. With the kit on a drive, that can take a few
    // seconds (a database finishes writing), so the window goes first.
    private func goodbye() {
        if drive != nil {
            window?.orderOut(nil)
            CATransaction.flush()
        }
        helper.stop(within: drive == nil ? 3 : 40)
    }

    // ---- a kit on a drive

    // Ejecting the drive, in Finder say, first stops what runs from it and
    // quits OWN DevKit, so the Mac can let go of it.
    private func followDrive() {
        guard let at = (try? kit.resourceValues(forKeys: [.volumeURLKey]))?.volume, let s = DASessionCreate(nil) else { return }
        (drive, disks) = (at, s)
        DASessionScheduleWithRunLoop(s, CFRunLoopGetMain(), CFRunLoopMode.commonModes.rawValue)
        DARegisterDiskUnmountApprovalCallback(s, [kDADiskDescriptionVolumePathKey: at] as CFDictionary, { _, app in
            Unmanaged<App>.fromOpaque(app!).takeUnretainedValue().goodbye()
            exit(0) // the Mac waits for our answer, and this is it: nothing uses the drive any more
        }, Unmanaged.passUnretained(self).toOpaque())
    }

    // eject quits, and has the Mac eject the drive once we're gone.
    @objc private func eject() {
        guard let drive else { return }
        once("""
            /usr/sbin/diskutil eject "$0" >/dev/null 2>&1 || exec /usr/bin/osascript -e 'display alert "The drive is still in use" message \
            "OWN DevKit has stopped everything it ran from there, but another program has something on the drive open. Close it, then eject the drive in Finder."' >/dev/null
            """, drive.path)
        NSApp.terminate(nil)
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows: Bool) -> Bool { show(); return true }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { false }

    func applicationSupportsSecureRestorableState(_ app: NSApplication) -> Bool { true }

    // ---- the window

    @objc private func show() {
        wanted = true
        guard let page else { return } // it comes up once the helper is ready
        NSApp.setActivationPolicy(.regular)
        if window == nil { makeWindow(page) }
        window?.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }

    private func makeWindow(_ page: URL) {
        let size = NSRect(x: 0, y: 0, width: 1180, height: 800), style: NSWindow.StyleMask = [.titled, .closable, .miniaturizable, .resizable]
        let w: NSWindow = env["OWN_DEVKIT_TEST"] == "1" ? AnySizeWindow(contentRect: size, styleMask: style, backing: .buffered, defer: false)
            : NSWindow(contentRect: size, styleMask: style, backing: .buffered, defer: false)
        w.title = appName
        w.titleVisibility = .hidden // the page has the name and the mark
        w.titlebarAppearsTransparent = true
        w.backgroundColor = NSColor(name: nil) { isDark($0) ? NSColor(srgbRed: 12 / 255, green: 14 / 255, blue: 17 / 255, alpha: 1) : .white }
        w.isReleasedWhenClosed = false
        w.minSize = NSSize(width: 760, height: 520)
        w.delegate = self
        w.center()
        w.setFrameAutosaveName("main")
        let c = WKWebViewConfiguration()
        c.preferences.isElementFullscreenEnabled = false
        let v = WKWebView(frame: .zero, configuration: c)
        v.navigationDelegate = self
        v.uiDelegate = self
        v.underPageBackgroundColor = .clear
        v.isHidden = true // until there's something in it, so nothing flashes white
        v.pageZoom = zoom
        w.contentView = v
        v.load(URLRequest(url: page))
        (window, web) = (w, v)
        wear()
    }

    // wear: the window has the look picked in it, light or dark, or the
    // Mac's own; the page inside sees which, and follows.
    private func wear() {
        window?.appearance = look == "light" ? NSAppearance(named: .aqua) : look == "dark" ? NSAppearance(named: .darkAqua) : nil
    }

    // Closed, OWN DevKit is only in the menu bar, and the page's memory is
    // free again; without the icon there, closing the window quits it.
    func windowWillClose(_ n: Notification) {
        web?.navigationDelegate = nil
        web?.uiDelegate = nil
        (window, web, wanted) = (nil, nil, false)
        guard trayOn else { NSApp.terminate(nil); return }
        NSApp.setActivationPolicy(.accessory)
        helper.ask("closed")
    }

    private func run(_ js: String) { show(); web?.evaluateJavaScript(js) }
    @objc private func settings() { run("go('settings')") }
    @objc private func newProject() { run("go('projects'); newProject()") }
    @objc private func anything() { run("openPalette()") }
    @objc private func help() { NSWorkspace.shared.open(URL(string: "https://zaimzamzuri.my/own-devkit/")!) }

    private var zoom: CGFloat {
        get { let z = UserDefaults.standard.double(forKey: "zoom"); return z == 0 ? 1 : z }
        set { UserDefaults.standard.set(min(2, max(0.6, newValue)), forKey: "zoom"); web?.pageZoom = zoom }
    }
    @objc private func bigger() { zoom += 0.1 }
    @objc private func smaller() { zoom -= 0.1 }
    @objc private func actualSize() { zoom = 1 }

    // ---- the menu bar

    private func makeMenu() {
        func item(_ m: NSMenu, _ title: String, _ action: Selector?, _ key: String = "", _ mask: NSEvent.ModifierFlags = .command, mine: Bool = false) {
            let i = m.addItem(withTitle: title, action: action, keyEquivalent: key)
            i.keyEquivalentModifierMask = mask
            if mine { i.target = self }
        }
        let bar = NSMenu()
        func menu(_ title: String, _ fill: (NSMenu) -> Void) {
            let i = NSMenuItem(), m = NSMenu(title: title)
            fill(m)
            i.submenu = m
            bar.addItem(i)
            if title == "Window" { NSApp.windowsMenu = m }
            if title == "Help" { NSApp.helpMenu = m }
        }
        menu(appName) { m in
            item(m, "About \(appName)", #selector(NSApplication.orderFrontStandardAboutPanel(_:)))
            m.addItem(.separator())
            item(m, "Settings…", #selector(settings), ",", mine: true)
            m.addItem(.separator())
            item(m, "Hide \(appName)", #selector(NSApplication.hide(_:)), "h")
            item(m, "Hide Others", #selector(NSApplication.hideOtherApplications(_:)), "h", [.command, .option])
            item(m, "Show All", #selector(NSApplication.unhideAllApplications(_:)))
            m.addItem(.separator())
            item(m, "Quit \(appName)", #selector(NSApplication.terminate(_:)), "q")
        }
        menu("File") { m in
            item(m, "New Project…", #selector(newProject), "n", mine: true)
            item(m, "Run Anything…", #selector(anything), "k", mine: true)
            m.addItem(.separator())
            item(m, "Close Window", #selector(NSWindow.performClose(_:)), "w")
        }
        menu("Edit") { m in
            item(m, "Undo", Selector(("undo:")), "z")
            item(m, "Redo", Selector(("redo:")), "z", [.command, .shift])
            m.addItem(.separator())
            item(m, "Cut", #selector(NSText.cut(_:)), "x")
            item(m, "Copy", #selector(NSText.copy(_:)), "c")
            item(m, "Paste", #selector(NSText.paste(_:)), "v")
            item(m, "Select All", #selector(NSText.selectAll(_:)), "a")
        }
        menu("View") { m in
            item(m, "Actual Size", #selector(actualSize), "0", mine: true)
            item(m, "Zoom In", #selector(bigger), "+", mine: true)
            item(m, "Zoom Out", #selector(smaller), "-", mine: true)
            m.addItem(.separator())
            item(m, "Enter Full Screen", #selector(NSWindow.toggleFullScreen(_:)), "f", [.command, .control])
        }
        menu("Window") { m in
            item(m, "Minimize", #selector(NSWindow.performMiniaturize(_:)), "m")
            item(m, "Zoom", #selector(NSWindow.performZoom(_:)))
        }
        menu("Help") { m in item(m, "\(appName) Website", #selector(help), mine: true) }
        NSApp.mainMenu = bar
    }

    private func showTray(_ on: Bool) {
        trayOn = on
        guard on != (tray != nil) else { return }
        if let t = tray {
            NSStatusBar.system.removeStatusItem(t)
            tray = nil
            if window == nil { show() }
            return
        }
        let t = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
        t.button?.image = Mark.menuBar()
        t.button?.toolTip = appName
        t.button?.setAccessibilityLabel(appName)
        let m = NSMenu()
        m.autoenablesItems = false
        m.delegate = self
        m.addItem(withTitle: "Open \(appName)", action: #selector(show), keyEquivalent: "").target = self
        state.isEnabled = false
        state.isHidden = state.title.isEmpty
        state.menu?.removeItem(state)
        m.addItem(state)
        m.addItem(.separator())
        backup = m.addItem(withTitle: "Back Up Now", action: #selector(backUp), keyEquivalent: "")
        m.addItem(withTitle: "Stop Everything", action: #selector(stopAll), keyEquivalent: "").target = self
        login = m.addItem(withTitle: "Open When You Sign In", action: #selector(atLogin), keyEquivalent: "")
        (backup.target, login.target, backup.isEnabled) = (self, self, false)
        m.addItem(.separator())
        if let drive { m.addItem(withTitle: "Eject “\(drive.lastPathComponent)”", action: #selector(eject), keyEquivalent: "").target = self }
        m.addItem(withTitle: "Quit \(appName)", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "")
        t.menu = m
        tray = t
        helper.ask("status")
    }

    func menuNeedsUpdate(_ menu: NSMenu) { helper.ask("status") } // the answer lands while it's open
    @objc private func backUp() { helper.ask("backup") }
    @objc private func stopAll() { helper.ask("stop") }
    @objc private func atLogin() { helper.ask("login") }

    // note shows, once, where OWN DevKit went when its window was closed.
    private func note() {
        guard let b = tray?.button else { return }
        let l = NSTextField(wrappingLabelWithString: "OWN DevKit is up here now, so backups keep their schedule. Its menu opens it again, or quits it.")
        l.preferredMaxLayoutWidth = 240
        l.translatesAutoresizingMaskIntoConstraints = false
        let v = NSView()
        v.addSubview(l)
        NSLayoutConstraint.activate([l.topAnchor.constraint(equalTo: v.topAnchor, constant: 14), l.bottomAnchor.constraint(equalTo: v.bottomAnchor, constant: -14),
                                     l.leadingAnchor.constraint(equalTo: v.leadingAnchor, constant: 16), l.trailingAnchor.constraint(equalTo: v.trailingAnchor, constant: -16)])
        let c = NSViewController(), p = NSPopover()
        c.view = v
        p.contentViewController = c
        p.behavior = .transient
        p.show(relativeTo: b.bounds, of: b, preferredEdge: .minY)
        told = p
        DispatchQueue.main.asyncAfter(deadline: .now() + 8) {
            p.animates = false // an animation waits while the screen is locked
            p.close()
        }
    }

    // ---- what the page needs of a browser

    func webView(_ v: WKWebView, didFinish n: WKNavigation!) { v.isHidden = false; window?.makeFirstResponder(v) }

    // The window shows OWN DevKit's own page; every other address opens in
    // the person's browser.
    func webView(_ v: WKWebView, decidePolicyFor a: WKNavigationAction, decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        if a.shouldPerformDownload { decisionHandler(.download); return }
        guard let u = a.request.url, let page else { decisionHandler(.cancel); return }
        if u.host == page.host && u.port == page.port { decisionHandler(.allow); return }
        if u.scheme == "http" || u.scheme == "https" { NSWorkspace.shared.open(u) }
        decisionHandler(.cancel)
    }

    func webView(_ v: WKWebView, createWebViewWith c: WKWebViewConfiguration, for a: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
        if let u = a.request.url, u.scheme == "http" || u.scheme == "https" { NSWorkspace.shared.open(u) }
        return nil
    }

    // The page's process ended (the Mac was short of memory): load it again.
    func webViewWebContentProcessDidTerminate(_ v: WKWebView) { if let page { v.load(URLRequest(url: page)) } }

    // An open question never stands in the way of Quit, or of an update.
    private func ask(_ text: String, _ buttons: [String], _ done: @escaping (Bool) -> Void) {
        let a = NSAlert()
        // the question in bold, what else there is to know under it
        if let end = text.range(of: "[.?!]\\s+", options: .regularExpression) {
            a.messageText = text[..<end.upperBound].trimmingCharacters(in: .whitespacesAndNewlines)
            a.informativeText = String(text[end.upperBound...])
        } else {
            a.messageText = text
        }
        buttons.forEach { a.addButton(withTitle: $0) }
        a.window.preventsApplicationTerminationWhenModal = false
        guard let window else { done(false); return }
        a.beginSheetModal(for: window) { done($0 == .alertFirstButtonReturn) }
    }

    func webView(_ v: WKWebView, runJavaScriptAlertPanelWithMessage m: String, initiatedByFrame f: WKFrameInfo, completionHandler: @escaping () -> Void) {
        ask(m, ["OK"]) { _ in completionHandler() }
    }

    func webView(_ v: WKWebView, runJavaScriptConfirmPanelWithMessage m: String, initiatedByFrame f: WKFrameInfo, completionHandler: @escaping (Bool) -> Void) {
        ask(m, ["OK", "Cancel"], completionHandler)
    }

    func webView(_ v: WKWebView, runOpenPanelWith p: WKOpenPanelParameters, initiatedByFrame f: WKFrameInfo, completionHandler: @escaping ([URL]?) -> Void) {
        let o = NSOpenPanel()
        o.canChooseFiles = true
        o.canChooseDirectories = p.allowsDirectories
        o.allowsMultipleSelection = p.allowsMultipleSelection
        o.preventsApplicationTerminationWhenModal = false
        guard let window else { completionHandler(nil); return }
        o.beginSheetModal(for: window) { completionHandler($0 == .OK ? o.urls : nil) }
    }

    // A file the page makes (a stack file) goes to Downloads, and is shown there.
    func webView(_ v: WKWebView, navigationAction a: WKNavigationAction, didBecome d: WKDownload) { d.delegate = self }

    func download(_ d: WKDownload, decideDestinationUsing r: URLResponse, suggestedFilename name: String, completionHandler: @escaping (URL?) -> Void) {
        let dir = env["OWN_DEVKIT_TEST"] == "1" ? kit : FileManager.default.urls(for: .downloadsDirectory, in: .userDomainMask)[0]
        var to = dir.appendingPathComponent(name), n = 2
        while FileManager.default.fileExists(atPath: to.path) {
            let u = URL(fileURLWithPath: name)
            to = dir.appendingPathComponent("\(u.deletingPathExtension().lastPathComponent) \(n)").appendingPathExtension(u.pathExtension)
            n += 1
        }
        saved[ObjectIdentifier(d)] = to
        completionHandler(to)
    }

    func downloadDidFinish(_ d: WKDownload) {
        if let to = saved.removeValue(forKey: ObjectIdentifier(d)), env["OWN_DEVKIT_TEST"] != "1" { NSWorkspace.shared.activateFileViewerSelecting([to]) }
    }

    func download(_ d: WKDownload, didFailWithError e: Error, resumeData: Data?) {
        saved.removeValue(forKey: ObjectIdentifier(d))
        ask("The file couldn't be saved: \(e.localizedDescription)", ["OK"]) { _ in }
    }

    // ---- automated tests

    // With OWN_DEVKIT_TEST=1, a line written to the file "do" in the kit
    // does what a click does, and its answer is in the file "did".
    private func testCommand() {
        let ask = kit.appendingPathComponent("do"), answer = kit.appendingPathComponent("did")
        guard let line = try? String(contentsOf: ask, encoding: .utf8) else { return }
        try? FileManager.default.removeItem(at: ask)
        func did(_ s: String) { try? s.write(to: answer, atomically: true, encoding: .utf8) }
        let w = line.trimmingCharacters(in: .whitespacesAndNewlines).split(separator: " ", maxSplits: 1).map(String.init)
        switch w.first {
        case "show": show(); did("ok")
        case "close": window?.performClose(nil); did("ok")
        case "quit": did("ok"); NSApp.terminate(nil)
        case "stop": stopAll(); did("ok")
        case "login": atLogin(); did("ok")
        case "menu":
            helper.ask("status")
            DispatchQueue.main.asyncAfter(deadline: .now() + 1) {
                did((self.tray?.menu?.items ?? []).map { $0.isSeparatorItem ? "--" : "\($0.title)\($0.isEnabled ? "" : " (off)")\($0.state == .on ? " (on)" : "")\($0.isHidden ? " (hidden)" : "")" }.joined(separator: "\n"))
            }
        case "state": did("window \(window != nil) tray \(tray != nil) dock \(NSApp.activationPolicy() == .regular) look \(look) dark \(isDark(window?.effectiveAppearance ?? NSApp.effectiveAppearance)) sheets \(window?.sheets.count ?? 0) note \(told?.isShown ?? false)")
        case "size": // the window's, in points, also larger than the screen
            let n = (w.count > 1 ? w[1] : "").split(separator: " ").compactMap { Double($0) }
            guard let window, n.count == 2 else { did("no window, or no size"); return }
            window.setFrame(NSRect(x: 0, y: 0, width: n[0], height: n[1]), display: true)
            did("\(Int(window.frame.width)) x \(Int(window.frame.height))")
        case "answer": // the question on the window: ok or cancel
            guard let window, let s = window.sheets.first else { did("no question"); return }
            window.endSheet(s, returnCode: w.last == "ok" ? .alertFirstButtonReturn : .alertSecondButtonReturn)
            did("ok")
        case "js":
            guard let web else { did("no window"); return }
            web.callAsyncJavaScript(w.count > 1 ? w[1] : "", arguments: [:], in: nil, in: .page) { r in
                switch r {
                case .success(let v): did(v as? String ?? String(describing: v))
                case .failure(let e): did("error: \(e.localizedDescription)")
                }
            }
        case "shot":
            guard w.count == 2, let web, let window else { did("no window"); return }
            if let v = window.sheets.first?.contentView, let rep = v.bitmapImageRepForCachingDisplay(in: v.bounds) { // a question, by itself
                v.cacheDisplay(in: v.bounds, to: rep)
                try? rep.representation(using: .png, properties: [:])?.write(to: URL(fileURLWithPath: w[1]))
                did("the question")
                return
            }
            web.takeSnapshot(with: nil) { image, _ in
                // the page as it's drawn, under the window's own title bar
                guard let image, let frame = window.contentView?.superview, let rep = frame.bitmapImageRepForCachingDisplay(in: frame.bounds) else { did("no picture"); return }
                frame.cacheDisplay(in: frame.bounds, to: rep)
                NSGraphicsContext.saveGraphicsState()
                NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
                image.draw(in: NSRect(origin: .zero, size: web.frame.size))
                NSGraphicsContext.restoreGraphicsState()
                try? rep.representation(using: .png, properties: [:])?.write(to: URL(fileURLWithPath: w[1]))
                did("ok")
            }
        default: did("what?")
        }
    }
}

// The window in automated tests: any size, whatever the screen's.
final class AnySizeWindow: NSWindow {
    override func constrainFrameRect(_ frame: NSRect, to screen: NSScreen?) -> NSRect { frame }
}

// ------------------------------------------------------------------ the icon

// OWN DevKit's mark: the Project OWN one (an ink square, a signal-red ring
// open towards the top-right corner, a wireframe globe leaving it) with </>
// in the ring, the same shapes as internal/ui/web/icon.svg, at any size.
enum Mark {
    private static func shapes(ring: NSColor, line: NSColor, bold: CGFloat = 1) {
        let r = NSBezierPath()
        r.appendArc(withCenter: NSPoint(x: 16, y: 16), radius: 8, startAngle: -3, endAngle: 273, clockwise: false)
        r.lineWidth = 3.8
        r.lineCapStyle = .round
        ring.setStroke()
        r.stroke()
        line.setStroke()
        let o = NSBezierPath(ovalIn: NSRect(x: 23.07 - 3.3, y: 8.93 - 3.3, width: 6.6, height: 6.6))
        o.lineWidth = 0.8 * bold
        o.stroke()
        let m = NSBezierPath(ovalIn: NSRect(x: 23.07 - 1.4, y: 8.93 - 3.3, width: 2.8, height: 6.6))
        for (x1, x2, y) in [(19.77, 26.37, 8.93), (20.24, 25.9, 7.23), (20.24, 25.9, 10.63)] {
            m.move(to: NSPoint(x: x1, y: y))
            m.line(to: NSPoint(x: x2, y: y))
        }
        m.lineWidth = 0.5 * bold
        m.lineCapStyle = .round
        m.stroke()
        let c = NSBezierPath()
        for line in [[(13.75, 14.05), (12.25, 16), (13.75, 17.95)], [(18.25, 14.05), (19.75, 16), (18.25, 17.95)], [(16.68, 13.6), (15.32, 18.4)]] {
            c.move(to: NSPoint(x: line[0].0, y: line[0].1))
            for p in line.dropFirst() { c.line(to: NSPoint(x: p.0, y: p.1)) }
        }
        c.lineWidth = 1.1 * bold
        c.lineCapStyle = .round
        c.lineJoinStyle = .round
        c.stroke()
    }

    // The app's icon, on the shape and margins macOS gives icons.
    static func png(_ px: Int) -> Data? {
        guard let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: px, pixelsHigh: px, bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
                                         colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0), let ctx = NSGraphicsContext(bitmapImageRep: rep) else { return nil }
        NSGraphicsContext.saveGraphicsState()
        defer { NSGraphicsContext.restoreGraphicsState() }
        NSGraphicsContext.current = ctx
        let k = CGFloat(px) / 1024, t = NSAffineTransform()
        t.translateX(by: 0, yBy: CGFloat(px))
        t.scaleX(by: k, yBy: -k) // y goes down, as in the other versions
        t.concat()
        NSColor(srgbRed: 22 / 255, green: 21 / 255, blue: 15 / 255, alpha: 1).setFill()
        NSBezierPath(roundedRect: NSRect(x: 100, y: 100, width: 824, height: 824), xRadius: 186, yRadius: 186).fill()
        let s = NSAffineTransform()
        s.translateX(by: 100, yBy: 100)
        s.scale(by: 824 / 32)
        s.concat()
        shapes(ring: NSColor(srgbRed: 226 / 255, green: 73 / 255, blue: 47 / 255, alpha: 1), line: NSColor(srgbRed: 242 / 255, green: 239 / 255, blue: 231 / 255, alpha: 1))
        ctx.flushGraphics()
        return rep.representation(using: .png, properties: [:])
    }

    static func menuBar() -> NSImage {
        let i = NSImage(size: NSSize(width: 18, height: 18), flipped: true) { _ in
            let t = NSAffineTransform()
            t.scale(by: 18 / 23)
            t.translateX(by: -5.5, yBy: -4)
            t.concat()
            shapes(ring: .black, line: .black, bold: 1.2)
            return true
        }
        i.isTemplate = true
        return i
    }

    // The pictures iconutil makes an .icns from.
    static func writeSet(_ dir: String) {
        try? FileManager.default.createDirectory(atPath: dir, withIntermediateDirectories: true)
        for s in [16, 32, 128, 256, 512] {
            try? png(s)?.write(to: URL(fileURLWithPath: "\(dir)/icon_\(s)x\(s).png"))
            try? png(s * 2)?.write(to: URL(fileURLWithPath: "\(dir)/icon_\(s)x\(s)@2x.png"))
        }
    }
}

// ------------------------------------------------------------------ start

if arguments.count == 3 && arguments[1] == "--make-icon" {
    Mark.writeSet(arguments[2])
    exit(0)
}
signal(SIGPIPE, SIG_IGN)
// One copy at a time, as they'd share the kit: a second one brings up the
// first one's window, and leaves.
try? FileManager.default.createDirectory(at: kit, withIntermediateDirectories: true)
let one = open(kit.appendingPathComponent("app.lock").path, O_CREAT | O_RDWR | O_CLOEXEC, 0o600)
if one >= 0 && flock(one, LOCK_EX | LOCK_NB) != 0 {
    let first = NSRunningApplication.runningApplications(withBundleIdentifier: Bundle.main.bundleIdentifier ?? "").first { $0.processIdentifier != getpid() }
    if let at = first?.bundleURL, !arguments.contains("--tray") { NSWorkspace.shared.open(at) }
    exit(0)
}
// Asked to close by another program, such as the one-line installer when it
// updates the app: the same as Quit.
signal(SIGTERM, SIG_IGN)
let asked = DispatchSource.makeSignalSource(signal: SIGTERM, queue: .main)
asked.setEventHandler { NSApp.terminate(nil) }
asked.resume()
let delegate = App()
NSApplication.shared.delegate = delegate
NSApplication.shared.setActivationPolicy(arguments.contains("--tray") ? .accessory : .regular)
NSApplication.shared.run()
