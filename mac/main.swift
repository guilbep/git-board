// git-board for the Mac: home's page in a window of its own, drawn by
// macOS's web engine. The program beside it (Contents/Helpers/git-board) does
// the work; this file is the window, the menu and the folder's choice.
import AppKit
import WebKit

struct Failed: Error { let says: String }

/// The person's own PATH: an icon gets a short one, without their git or gh.
let environment: [String: String] = {
  var env = ProcessInfo.processInfo.environment
  let shell = env["SHELL"] ?? "/bin/zsh"
  if let said = try? run(shell, ["-l", "-c", "printf '\\n%s' \"$PATH\""], env), let path = said.split(separator: "\n").last, path.contains("/") {
    env["PATH"] = String(path)
  }
  return env
}()

/// Runs a program to its end, and answers what it printed.
func run(_ program: String, _ args: [String], _ env: [String: String]) throws -> String {
  let p = Process(), out = Pipe(), err = Pipe()
  p.executableURL = URL(fileURLWithPath: program)
  p.arguments = args
  p.environment = env
  p.standardInput = FileHandle.nullDevice
  p.standardOutput = out
  p.standardError = err
  try p.run()
  var wrong = Data()
  let read = DispatchGroup()
  DispatchQueue.global().async(group: read) { wrong = err.fileHandleForReading.readDataToEndOfFile() }
  let said = out.fileHandleForReading.readDataToEndOfFile()
  read.wait()
  p.waitUntilExit()
  if p.terminationStatus != 0 { throw Failed(says: String(decoding: wrong, as: UTF8.self)) }
  return String(decoding: said, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
}

func board(_ args: String...) throws -> String {
  try run(Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/git-board").path, ["home"] + args, environment)
}

/// A page of git-board itself: home and its boards are on this computer.
func ours(_ url: URL?) -> Bool {
  guard let url, !url.absoluteString.isEmpty else { return true } // a window whose address comes after
  return url.scheme == "about" || url.scheme == "blob" || url.scheme == "http" && ["localhost", "127.0.0.1", "::1"].contains(url.host)
}

final class App: NSObject, NSApplicationDelegate, NSWindowDelegate, WKNavigationDelegate, WKUIDelegate, WKDownloadDelegate {
  var pages: [NSWindow: WKWebView] = [:]
  var titles: [NSWindow: NSKeyValueObservation] = [:]
  var home: NSWindow?
  var web: WKWebView? { NSApp.keyWindow.flatMap { pages[$0] } ?? home.flatMap { pages[$0] } }

  func applicationDidFinishLaunching(_: Notification) {
    NSApp.mainMenu = menu()
    start()
  }

  // the windows can close: a press on the Dock's icon opens home again
  func applicationShouldHandleReopen(_: NSApplication, hasVisibleWindows seen: Bool) -> Bool {
    if !seen { start() }
    return true
  }

  /// Starts home when none runs, and shows it. The first time it asks where the
  /// repositories are.
  func start(in folder: String? = nil) {
    DispatchQueue.global().async {
      let address = Result { () throws -> String? in
        if let folder {
          _ = try? board("stop")
          _ = try board("folder", folder)
        } else if !(try board("folder")).hasPrefix("/") {
          return nil
        }
        return try board("app", "--address")
      }
      DispatchQueue.main.async {
        switch address {
        case .success(let text?):
          guard let url = URL(string: text) else { return self.say("git-board did not open", text) }
          let window = self.home ?? self.open(WKWebViewConfiguration())
          self.home = window
          self.pages[window]?.load(URLRequest(url: url))
          window.makeKeyAndOrderFront(nil)
          NSApp.activate(ignoringOtherApps: true)
        case .success(nil): self.choose()
        case .failure(let e): self.say("git-board did not open", (e as? Failed)?.says ?? e.localizedDescription)
        }
      }
    }
  }

  @objc func choose() {
    let panel = NSOpenPanel()
    panel.canChooseFiles = false
    panel.canChooseDirectories = true
    panel.canCreateDirectories = true
    panel.message = "Choose the folder that holds your repositories."
    panel.prompt = "Use this folder"
    if panel.runModal() == .OK, let url = panel.url { start(in: url.path) }
  }

  func say(_ title: String, _ text: String) {
    let alert = NSAlert()
    alert.messageText = title
    alert.informativeText = String(text.prefix(600))
    alert.runModal()
  }

  /// A window with a page. A board is a tab beside home.
  func open(_ config: WKWebViewConfiguration) -> NSWindow {
    let window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 1240, height: 820), styleMask: [.titled, .closable, .miniaturizable, .resizable], backing: .buffered, defer: false)
    let page = WKWebView(frame: .zero, configuration: config)
    page.navigationDelegate = self
    page.uiDelegate = self
    page.allowsBackForwardNavigationGestures = true
    page.allowsMagnification = true
    window.isReleasedWhenClosed = false
    window.contentView = page
    window.delegate = self
    window.title = "git-board"
    window.minSize = NSSize(width: 390, height: 400)
    window.tabbingMode = .preferred
    window.center()
    if home == nil { window.setFrameAutosaveName("home") }
    pages[window] = page
    titles[window] = page.observe(\.title) { page, _ in
      if let title = page.title, !title.isEmpty { page.window?.title = title }
    }
    return window
  }

  func windowWillClose(_ n: Notification) {
    guard let window = n.object as? NSWindow else { return }
    titles[window] = nil
    pages[window] = nil
    if window == home { home = nil }
  }

  // a page's own links stay here, and all others go to the person's browser
  func webView(_ page: WKWebView, decidePolicyFor action: WKNavigationAction, decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
    if action.shouldPerformDownload { return decisionHandler(.download) }
    if ours(action.request.url) || action.targetFrame?.isMainFrame == false { return decisionHandler(.allow) }
    decisionHandler(.cancel)
    outside(action.request.url)
  }

  func webView(_ page: WKWebView, decidePolicyFor response: WKNavigationResponse, decisionHandler: @escaping (WKNavigationResponsePolicy) -> Void) {
    decisionHandler(response.canShowMIMEType ? .allow : .download)
  }

  func webView(_ page: WKWebView, createWebViewWith config: WKWebViewConfiguration, for action: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
    guard ours(action.request.url) else {
      outside(action.request.url)
      return nil
    }
    let window = open(config)
    (page.window ?? home)?.addTabbedWindow(window, ordered: .above)
    window.makeKeyAndOrderFront(nil)
    return pages[window]
  }

  func outside(_ url: URL?) {
    if let url, ["https", "http", "mailto"].contains(url.scheme) { NSWorkspace.shared.open(url) }
  }

  func webViewDidClose(_ page: WKWebView) { page.window?.close() }

  // home stopped, or was started again since: its address is asked anew
  func webView(_ page: WKWebView, didFailProvisionalNavigation _: WKNavigation!, withError error: Error) {
    let why = error as NSError
    if why.domain == NSURLErrorDomain && why.code == NSURLErrorCannotConnectToHost && page.window == home { start() }
  }

  func webView(_ page: WKWebView, runJavaScriptAlertPanelWithMessage text: String, initiatedByFrame: WKFrameInfo, completionHandler: @escaping () -> Void) {
    say("git-board", text)
    completionHandler()
  }

  func webView(_ page: WKWebView, runJavaScriptConfirmPanelWithMessage text: String, initiatedByFrame: WKFrameInfo, completionHandler: @escaping (Bool) -> Void) {
    let alert = NSAlert()
    alert.messageText = text
    alert.addButton(withTitle: "OK")
    alert.addButton(withTitle: "Cancel")
    completionHandler(alert.runModal() == .alertFirstButtonReturn)
  }

  func webView(_ page: WKWebView, runOpenPanelWith parameters: WKOpenPanelParameters, initiatedByFrame: WKFrameInfo, completionHandler: @escaping ([URL]?) -> Void) {
    let panel = NSOpenPanel()
    panel.allowsMultipleSelection = parameters.allowsMultipleSelection
    completionHandler(panel.runModal() == .OK ? panel.urls : nil)
  }

  func webView(_ page: WKWebView, navigationAction: WKNavigationAction, didBecome download: WKDownload) { download.delegate = self }
  func webView(_ page: WKWebView, navigationResponse: WKNavigationResponse, didBecome download: WKDownload) { download.delegate = self }
  func download(_ download: WKDownload, decideDestinationUsing _: URLResponse, suggestedFilename name: String, completionHandler: @escaping (URL?) -> Void) {
    let panel = NSSavePanel()
    panel.nameFieldStringValue = name
    let at = panel.runModal() == .OK ? panel.url : nil
    if let at { try? FileManager.default.removeItem(at: at) } // the panel asked
    completionHandler(at)
  }

  @objc func reload() { web?.reload() }
  @objc func back() { web?.goBack() }
  @objc func forward() { web?.goForward() }
  @objc func larger() { web?.pageZoom *= 1.1 }
  @objc func smaller() { web?.pageZoom /= 1.1 }
  @objc func normal() { web?.pageZoom = 1 }
  @objc func showHome() { if let home { home.makeKeyAndOrderFront(nil) } else { start() } }

  func menu() -> NSMenu {
    typealias Item = (String, Selector?, String)
    let line: Item = ("", nil, "")
    func add(_ title: String, _ items: [Item], to bar: NSMenu) -> NSMenu {
      let menu = NSMenu(title: title)
      for (name, does, key) in items {
        let item = name.isEmpty ? NSMenuItem.separator() : NSMenuItem(title: name, action: does, keyEquivalent: key)
        if key == "f" || key == "h" && name == "Hide Others" { item.keyEquivalentModifierMask = key == "f" ? [.command, .control] : [.command, .option] }
        menu.addItem(item)
      }
      let holder = NSMenuItem()
      holder.submenu = menu
      bar.addItem(holder)
      return menu
    }
    let bar = NSMenu()
    _ = add("git-board", [("About git-board", #selector(NSApplication.orderFrontStandardAboutPanel(_:)), ""), line, ("Change the Folder…", #selector(choose), "o"), line,
      ("Hide git-board", #selector(NSApplication.hide(_:)), "h"), ("Hide Others", #selector(NSApplication.hideOtherApplications(_:)), "h"), line, ("Quit git-board", #selector(NSApplication.terminate(_:)), "q")], to: bar)
    _ = add("Edit", [("Undo", Selector(("undo:")), "z"), ("Redo", Selector(("redo:")), "Z"), line, ("Cut", #selector(NSText.cut(_:)), "x"), ("Copy", #selector(NSText.copy(_:)), "c"),
      ("Paste", #selector(NSText.paste(_:)), "v"), ("Select All", #selector(NSText.selectAll(_:)), "a")], to: bar)
    _ = add("View", [("Reload", #selector(reload), "r"), ("Back", #selector(back), "["), ("Forward", #selector(forward), "]"), line, ("Actual Size", #selector(normal), "0"), ("Zoom In", #selector(larger), "+"),
      ("Zoom Out", #selector(smaller), "-"), line, ("Enter Full Screen", #selector(NSWindow.toggleFullScreen(_:)), "f")], to: bar)
    NSApp.windowsMenu = add("Window", [("Home", #selector(showHome), "1"), line, ("Minimize", #selector(NSWindow.performMiniaturize(_:)), "m"), ("Close", #selector(NSWindow.performClose(_:)), "w")], to: bar)
    return bar
  }
}

let app = NSApplication.shared
let delegate = App()
app.delegate = delegate
app.setActivationPolicy(.regular)
app.run()
