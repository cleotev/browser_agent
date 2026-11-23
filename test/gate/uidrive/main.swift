// uidrive: read and drive the window of one named process, for the gate harness
// (spec 17.1, issue #26). It grew from research/ax_press.swift.
// Build: swiftc -O -o uidrive test/gate/uidrive/main.swift
//
// Every action names a pid. Nothing acts on an app name. A key goes to the named pid,
// and the guards require that pid to be the front app with no window of another
// process above it.
// Keys, clicks and drags reach the system through postGuarded only, and the guards
// run before each key, click or drag. press and activate go to the pid through
// the Accessibility API, so they need no guard. activate then waits on the reads of
// the guards of a key, and it sends no input. Usage is parsed in full before any of
// this runs.
import AppKit
import ApplicationServices
import Foundation

enum Exit {
    static let error: Int32 = 1
    static let usage: Int32 = 2
    static let focusGuard: Int32 = 3
    static let noMatch: Int32 = 4
    static let manyMatches: Int32 = 5
}

let usageText = """
    usage: uidrive <command>
      check                          print accessibility=, screen_recording=, screen_locked=,
                                     cliclick=, front_known=, default_browser=
      front                          print the front pid
      guard <pid>                    exit 3 unless pid is the front pid
      list <pid> [select]            print each match
      read <pid> <select>            print the attributes of one match
      press <pid> <select>           perform an action on one match
      windows <pid>                  print id, bounds and scale, front window first
      shot <pid> <png> [id]          capture one window of the pid to png
      activate <pid>                 bring the pid to the front, then read the front pid and the
                                     key-focus check of a key every 0.1 s until both pass, at
                                     most 30 reads; exit 3 at the limit
      key <pid> <spec>               send one key, such as cmd+shift+g or return, to the pid
      type <pid> <text>              send text to the pid, one guarded key at a time
      click <pid> <x> <y> [--right]  click at window points of the pid's front window
      click-on <pid> <select>        click the center of one match, with the guards of click
      drag <pid> <x1> <y1> <x2> <y2> [--hold <ms>]
                                     press at x1,y1, move to x2,y2, hold, release, in window
                                     points as for click; hold 0 to 30000, default 3000;
                                     prints held x,y in screen points, then released
      usage-check <verb> ...         parse a command line and exit 0, with no path to input
      front-parse <front> <info> <pid>
                                     apply the guard to given lsappinfo text, with no path to
                                     input: exit 3 unless it shows that pid is the front pid
      key-focus-parse <pid> <rows>
                                     apply the key-focus check to given rows, with no path to
                                     input: one line each, front to back, "window <id> <pid>
                                     <layer> <x> <y> <w> <h>" or "display <x> <y> <w> <h>";
                                     a last word "cursor" on a window row names it the
                                     Cursor window of WindowServer
      click-point-parse <pid> <x> <y> <rows> [<match>]
                                     match: "<x> <y> <w> <h>", the window frame of a match
                                     in screen points; apply the window check of click, or
                                     with match that of click-on, at screen point x,y to
                                     given rows as for key-focus-parse, with no path to input
      activate-parse <pid> <read> [<read> ...]
                                     apply the wait of activate to given reads, with no path to
                                     input and no gap: each read is a line "front <pid>" or
                                     "front unknown", then a line "windows unknown" or rows as
                                     for key-focus-parse; the last read repeats to the limit
      tree-parse <tree> <select>     apply the select and the one-match rule of press to a
                                     given tree, with no path to input: one node on each line
                                     in walk order, "<depth> <role>" and then a space and its
                                     AXTitle, if any; print the match as press does

    select:
      --role <AXRole>     exact role
      --name <prefix>     case-insensitive prefix of AXTitle, AXDescription, AXValue, AXHelp
      --contains <text>   case-insensitive part of the same four attributes
      --menu              search the menu bar, not the windows; not for click-on
      --outer             skip a match inside another match with the same texts (a copy)
      --index <n>         take match n, counted from 0 in the order list prints
      --action <AXName>   press only, default AXPress
    read, press and click-on need --role, --name or --contains.

    exit: 0 ok, 1 error, 2 usage, 3 focus guard, 4 no match, 5 more than one match

    """

// These limits come from research/ax_press.swift.
let maxWalkDepth = 40
let maxWalkNodes = 60000
// Web content in Chrome needs time to build its tree after AXManualAccessibility.
let manualAccessibilityWait: TimeInterval = 1.5
let listClip = 200
let shotLimit: TimeInterval = 15
let clickLimit: TimeInterval = 15
let toolKillWait: TimeInterval = 1
let lsappinfo = "/usr/bin/lsappinfo"
let frontReadLimit: TimeInterval = 2
let keyGap: useconds_t = 20_000
// Part of the set that made Return close the go-to sheet of the file panel. The
// live runs do not separate the three. test/gate/README.md has them under Key delivery.
let keyHold: useconds_t = 30_000
let dragDefaultHoldMs = 3000
let dragMaxHoldMs = 30000
let dragFirstStep: CGFloat = 12
let dragStepGap: useconds_t = 150_000
let dragHoldSliceMs = 50
let dragFrontCheckMs = 250
// The wait of activate: about 3 s plus the reads, the 30 reads of INV_FRONT_TRIES of #106.
// test/gate/README.md, Key focus, has the bounds.
let activateReads = 30
let activateGap: useconds_t = 100_000

func die(_ code: Int32, _ message: String) -> Never {
    fputs("uidrive: \(message)\n", stderr)
    exit(code)
}

func usage(_ problem: String) -> Never {
    fputs("uidrive: \(problem)\n\(usageText)", stderr)
    exit(Exit.usage)
}

// MARK: - Arguments

struct Selector {
    var role: String?
    var name: String?
    var contains: String?
    var menu = false
    var outer = false
    var index: Int?
    var action: String?
}

struct KeyStroke {
    let code: CGKeyCode
    let flags: CGEventFlags
}

enum Command {
    case check
    case front
    case guardFront(pid_t)
    case list(pid_t, Selector)
    case read(pid_t, Selector)
    case press(pid_t, Selector)
    case windows(pid_t)
    case shot(pid_t, String, CGWindowID?)
    case activate(pid_t)
    case key(pid_t, KeyStroke)
    case type(pid_t, [Unicode.Scalar])
    case click(pid_t, Double, Double, right: Bool)
    case clickOn(pid_t, Selector)
    case drag(pid_t, from: CGPoint, to: CGPoint, holdMs: Int)
}

// US ANSI virtual key codes, the same values as Carbon's kVK_ names.
let keyCodes: [String: CGKeyCode] = [
    "a": 0, "s": 1, "d": 2, "f": 3, "h": 4, "g": 5, "z": 6, "x": 7, "c": 8, "v": 9,
    "b": 11, "q": 12, "w": 13, "e": 14, "r": 15, "y": 16, "t": 17,
    "1": 18, "2": 19, "3": 20, "4": 21, "6": 22, "5": 23, "=": 24, "9": 25, "7": 26,
    "-": 27, "8": 28, "0": 29, "]": 30, "o": 31, "u": 32, "[": 33, "i": 34, "p": 35,
    "l": 37, "j": 38, "'": 39, "k": 40, ";": 41, "\\": 42, ",": 43, "/": 44,
    "n": 45, "m": 46, ".": 47, "`": 50,
    "return": 36, "enter": 36, "tab": 48, "space": 49, "delete": 51, "backspace": 51,
    "escape": 53, "esc": 53, "forwarddelete": 117,
    "home": 115, "end": 119, "pageup": 116, "pagedown": 121,
    "left": 123, "right": 124, "down": 125, "up": 126,
    "f1": 122, "f2": 120, "f3": 99, "f4": 118, "f5": 96, "f6": 97,
    "f7": 98, "f8": 100, "f9": 101, "f10": 109, "f11": 103, "f12": 111,
]

let modifierFlags: [String: CGEventFlags] = [
    "cmd": .maskCommand, "command": .maskCommand,
    "shift": .maskShift,
    "opt": .maskAlternate, "option": .maskAlternate, "alt": .maskAlternate,
    "ctrl": .maskControl, "control": .maskControl,
]

func parsePid(_ text: String) -> pid_t {
    guard let pid = pid_t(text), pid > 0 else { usage("bad pid: \(text)") }
    return pid
}

func parseKey(_ spec: String) -> KeyStroke {
    let parts = spec.lowercased().components(separatedBy: "+")
    guard let code = keyCodes[parts[parts.count - 1]] else { usage("bad key: \(spec)") }
    var flags: CGEventFlags = []
    for part in parts.dropLast() {
        guard let flag = modifierFlags[part] else { usage("bad key: \(spec)") }
        flags.insert(flag)
    }
    return KeyStroke(code: code, flags: flags)
}

// A newline would press Return and could submit a form, so it must be a `key`.
func parseText(_ text: String) -> [Unicode.Scalar] {
    let scalars = Array(text.unicodeScalars)
    if scalars.isEmpty { usage("type needs text") }
    if scalars.contains(where: { $0.value < 0x20 || $0.value == 0x7f }) {
        usage("type refuses control characters, use key for those")
    }
    return scalars
}

func parsePoint(_ text: String) -> Double {
    guard let value = Double(text), value.isFinite, value >= 0 else {
        usage("bad window point: \(text)")
    }
    return value
}

// A screen point can be negative on a display left of or above the main display.
func parseScreenPoint(_ text: String) -> Double {
    guard let value = Double(text), value.isFinite else { usage("bad screen point: \(text)") }
    return value
}

// The match window of click-point-parse: "x y w h" in screen points, the frame that
// click-on reads from AX, so a part can have a fraction. A negative size is refused,
// because CGRect would read it as another frame (from general knowledge).
func parseMatchFrame(_ text: String) -> CGRect {
    let parts = text.split(separator: " ").map { Double($0) }
    guard parts.count == 4, let x = parts[0], let y = parts[1], let w = parts[2], let h = parts[3],
        [x, y, w, h].allSatisfy(\.isFinite), w >= 0, h >= 0
    else { usage("bad match window: \(text)") }
    return CGRect(x: x, y: y, width: w, height: h)
}

func parseSelector(_ args: ArraySlice<String>) -> Selector {
    var selector = Selector()
    var rest = args
    func value(_ flag: String) -> String {
        guard let next = rest.popFirst(), !next.isEmpty else { usage("\(flag) needs a value") }
        return next
    }
    while let flag = rest.popFirst() {
        switch flag {
        case "--role": selector.role = value(flag)
        case "--name": selector.name = value(flag).lowercased()
        case "--contains": selector.contains = value(flag).lowercased()
        case "--menu": selector.menu = true
        case "--outer": selector.outer = true
        case "--action": selector.action = value(flag)
        case "--index":
            let text = value(flag)
            guard let index = Int(text), index >= 0 else { usage("bad index: \(text)") }
            selector.index = index
        default: usage("unknown flag: \(flag)")
        }
    }
    return selector
}

func parse(_ args: [String]) -> Command {
    guard let verb = args.first else { usage("no command") }
    let rest = Array(args.dropFirst())
    func count(_ allowed: ClosedRange<Int>) {
        if !allowed.contains(rest.count) { usage("wrong arguments for \(verb)") }
    }
    func selector() -> (pid_t, Selector) {
        guard let first = rest.first else { usage("\(verb) needs a pid") }
        let selector = parseSelector(rest.dropFirst())
        if verb != "press" && selector.action != nil { usage("--action is for press only") }
        // A menu item has no point to click until its menu is open.
        if verb == "click-on" && selector.menu { usage("--menu is not for click-on") }
        if verb != "list" && selector.role == nil && selector.name == nil && selector.contains == nil {
            usage("\(verb) needs --role, --name or --contains")
        }
        return (parsePid(first), selector)
    }

    switch verb {
    case "check":
        count(0...0)
        return .check
    case "front":
        count(0...0)
        return .front
    case "guard":
        count(1...1)
        return .guardFront(parsePid(rest[0]))
    case "list":
        let (pid, selector) = selector()
        return .list(pid, selector)
    case "read":
        let (pid, selector) = selector()
        return .read(pid, selector)
    case "press":
        let (pid, selector) = selector()
        return .press(pid, selector)
    case "windows":
        count(1...1)
        return .windows(parsePid(rest[0]))
    case "shot":
        count(2...3)
        let png = rest[1]
        // screencapture would read a leading dash as a flag.
        if png.isEmpty || png.hasPrefix("-") { usage("bad png path: \(png)") }
        var isFolder: ObjCBool = false
        if FileManager.default.fileExists(atPath: png, isDirectory: &isFolder), isFolder.boolValue {
            usage("png path is a folder: \(png)")
        }
        var id: CGWindowID?
        if rest.count == 3 {
            guard let parsed = CGWindowID(rest[2]), parsed > 0 else {
                usage("bad window id: \(rest[2])")
            }
            id = parsed
        }
        return .shot(parsePid(rest[0]), png, id)
    case "activate":
        count(1...1)
        return .activate(parsePid(rest[0]))
    case "key":
        count(2...2)
        return .key(parsePid(rest[0]), parseKey(rest[1]))
    case "type":
        count(2...2)
        return .type(parsePid(rest[0]), parseText(rest[1]))
    case "click":
        count(3...4)
        if rest.count == 4 && rest[3] != "--right" { usage("unknown flag: \(rest[3])") }
        return .click(
            parsePid(rest[0]), parsePoint(rest[1]), parsePoint(rest[2]), right: rest.count == 4)
    case "click-on":
        let (pid, selector) = selector()
        return .clickOn(pid, selector)
    case "drag":
        count(5...7)
        var holdMs = dragDefaultHoldMs
        if rest.count > 5 {
            if rest[5] != "--hold" { usage("unknown flag: \(rest[5])") }
            if rest.count == 6 { usage("--hold needs a value") }
            guard let parsed = Int(rest[6]), (0...dragMaxHoldMs).contains(parsed) else {
                usage("bad hold: \(rest[6])")
            }
            holdMs = parsed
        }
        return .drag(
            parsePid(rest[0]),
            from: CGPoint(x: parsePoint(rest[1]), y: parsePoint(rest[2])),
            to: CGPoint(x: parsePoint(rest[3]), y: parsePoint(rest[4])),
            holdMs: holdMs)
    default:
        usage("unknown command: \(verb)")
    }
}

// MARK: - Focus guard

// The answer comes from launchservicesd, through a new lsappinfo process for each
// read, so no state stays in this process. NSWorkspace.frontmostApplication can go
// stale in a process with no run loop (from general knowledge, unverified), which
// would defeat a check before each key.
// The system-wide AX query is no source on macOS 27: it returns -25204 with any app
// in front. This must never exit, because drag reads it with the button down.
func frontPid() -> pid_t? {
    guard let front = capture(lsappinfo, ["front"]), let asn = parseFrontASN(front),
        let info = capture(lsappinfo, ["info", asn])
    else { return nil }
    return parseFrontPid(asn: asn, info: info)
}

// The main thread has no autorelease pool, and with none, each read kept two file
// descriptors open to the end of the process.
func capture(_ path: String, _ args: [String]) -> String? {
    autoreleasepool {
        let pipe = Pipe()
        guard case .exited(0) = runLimited(path, args, limit: frontReadLimit, stdout: pipe) else {
            return nil
        }
        // The read ends at the close of the last write end, so this one must close too.
        try? pipe.fileHandleForWriting.close()
        return String(bytes: pipe.fileHandleForReading.readDataToEndOfFile(), encoding: .utf8)
    }
}

// One line, such as ASN:0x0-0xd00d: and nothing else.
func parseFrontASN(_ text: String) -> String? {
    let asn = text.trimmingCharacters(in: .whitespacesAndNewlines)
    let parts = asn.split(separator: ":", omittingEmptySubsequences: false)
    guard asn.hasSuffix(":"), parts.count == 3, parts[0] == "ASN" else { return nil }
    let numbers = parts[1].split(separator: "-", omittingEmptySubsequences: false)
    let isHex = { (part: Substring) in
        part.hasPrefix("0x") && part.count > 2 && part.dropFirst(2).allSatisfy(\.isHexDigit)
    }
    return numbers.count == 2 && numbers.allSatisfy(isHex) ? asn : nil
}

// The first line must still mark this ASN as the front app, so a change of focus
// between the two lsappinfo calls reads as unknown. An app name can hold any text,
// so the mark must end the line.
func parseFrontPid(asn: String, info: String) -> pid_t? {
    let lines = info.components(separatedBy: "\n").map {
        $0.trimmingCharacters(in: .whitespaces)
    }
    guard lines[0].hasSuffix("\(asn) (in front)") else { return nil }
    let pidFields = lines.filter { $0.hasPrefix("pid = ") }
    guard pidFields.count == 1 else { return nil }
    let words = pidFields[0].split(separator: " ")
    guard words.count >= 3, let pid = pid_t(words[2]), pid > 0 else { return nil }
    return pid
}

// The rows of key-focus-parse and click-point-parse. A bad line is a usage error, so it
// never reads as no window. The last word cursor on a window row stands for the names that
// windowList reads, so the row is the Cursor window of WindowServer.
func parseWindowRows(_ text: String) -> ([WindowInfo], [CGRect]) {
    var windows = [WindowInfo]()
    var displays = [CGRect]()
    for line in text.split(separator: "\n") {
        var words = line.split(separator: " ").map(String.init)
        let isCursor = words.first == "window" && words.last == "cursor"
        if isCursor { words.removeLast() }
        let numbers = words.dropFirst().compactMap { Int($0) }
        guard numbers.count == words.count - 1 else { usage("bad row: \(line)") }
        func rect(_ at: Int) -> CGRect {
            CGRect(x: numbers[at], y: numbers[at + 1], width: numbers[at + 2], height: numbers[at + 3])
        }
        switch (words.first, numbers.count) {
        case ("window", 7):
            guard numbers[0] > 0, numbers[1] > 0, let id = CGWindowID(exactly: numbers[0]),
                let owner = pid_t(exactly: numbers[1])
            else { usage("bad row: \(line)") }
            windows.append(
                WindowInfo(
                    id: id, owner: owner, layer: numbers[2], bounds: rect(3), onScreen: true,
                    isCursor: isCursor))
        case ("display", 4):
            displays.append(rect(0))
        default:
            usage("bad row: \(line)")
        }
    }
    return (windows, displays)
}

func frontFault(front: pid_t?, _ pid: pid_t) -> String? {
    guard let front else { return "focus guard: front unknown" }
    return front == pid ? nil : "focus guard: front pid is \(front), not \(pid)"
}

func focusFault(_ pid: pid_t) -> String? { frontFault(front: frontPid(), pid) }

func requireFront(_ pid: pid_t) {
    if let fault = focusFault(pid) { die(Exit.focusGuard, fault) }
}

// A key goes to the window with key focus, and a non-activating panel of another process
// can hold that focus while the front pid stays the same. No read that the live runs of
// #73 tried shows key focus (test/gate/README.md, Key focus). A window with key focus is
// on screen, so this refuses on any on-screen window of another pid above the top window
// of the pid, in any layer, as checkedPoint does at the point of a click. It passes the
// windows of takesNoKey, which are more than passesClick passes: the menu bar, and every
// window in the cursor layer. A key window under the top window, or off screen, does not show.
// A key by pid cannot land in another process, so this guard is a second wall. With no
// window of the pid, as for cmd+n, only the layers above 0 count.
func keyFocusFault(_ pid: pid_t, in all: [WindowInfo], displays: [CGRect]) -> String? {
    let top = all.firstIndex { $0.layer == 0 && $0.owner == pid }
    let above = all[..<(top ?? all.endIndex)].first {
        $0.owner != pid && (top != nil || $0.layer > 0) && !takesNoKey($0, displays)
    }
    guard let above else { return nil }
    return "focus guard: pid \(above.owner) has window \(above.id) in layer \(above.layer) above pid \(pid)"
}

let menuBarLayers = [CGWindowLevelKey.mainMenuWindow, .statusWindow].map { Int(CGWindowLevelForKey($0)) }
let cursorLayer = Int(CGWindowLevelForKey(.cursorWindow))
let menuBarMaxHeight: CGFloat = 60

// The menu bar and its items, the cursor, and a window above layer 0 that covers a
// display, such as the Dock on this macOS, sit above every app and take no key focus.
// checkedPoint passes a covering window in the same way, at its point.
func takesNoKey(_ window: WindowInfo, _ displays: [CGRect]) -> Bool {
    let b = window.bounds
    if window.layer == cursorLayer { return true }
    if window.layer > 0 && displays.contains(where: { b.contains($0) }) { return true }
    return menuBarLayers.contains(window.layer) && b.height <= menuBarMaxHeight
        && displays.contains { $0.contains(b) && abs(b.minY - $0.minY) < 1 }
}

func activeDisplays() -> [CGRect] {
    var count: UInt32 = 0
    guard CGGetActiveDisplayList(0, nil, &count) == .success, count > 0 else { return [] }
    var ids = [CGDirectDisplayID](repeating: 0, count: Int(count))
    guard CGGetActiveDisplayList(count, &ids, &count) == .success else { return [] }
    return ids.prefix(Int(count)).map { CGDisplayBounds($0) }
}

// MARK: - The wait of activate

// The decision of the guards of a key on one read: the calls of the key path of postGuarded,
// in its order, with its refusal texts. That path is not this function, so a change to one
// needs the same change to the other. A window list that cannot be read ends a key with
// exit 3, and here it is a fault, so the wait goes on. As in postGuarded, the window list
// and the displays are read only after the front pid passes.
func keyReadFault(
    _ pid: pid_t, front: pid_t?, windows: @autoclosure () -> [WindowInfo]?,
    displays: @autoclosure () -> [CGRect]
) -> String? {
    if let fault = frontFault(front: front, pid) { return fault }
    guard let windows = windows() else { return noWindowListFault }
    return keyFocusFault(pid, in: windows, displays: displays())
}

// The front pid and the window order change some time after AXFrontmost returns (#106,
// #113). So activate reads until keyReadFault passes, with gap between reads and at most
// activateReads reads. read gives the fault of read n. This is a wait and no guard: the
// guards still run at each key, click and drag. At the limit it exits 3, a code that an AX
// error (1) never has, so a caller can tell the two apart.
func awaitKeyFocus(_ pid: pid_t, gap: useconds_t, since start: DispatchTime, _ read: (Int) -> String?) {
    var n = 1
    var fault = read(n)
    while fault != nil && n < activateReads {
        usleep(gap)
        n += 1
        fault = read(n)
    }
    let ms = (DispatchTime.now().uptimeNanoseconds - start.uptimeNanoseconds) / 1_000_000
    if let fault { die(Exit.focusGuard, "activate: \(fault), after \(n) reads in \(ms) ms") }
    print("activate \(pid): in front with key focus at read \(n), after \(ms) ms")
}

// One read of activate-parse: a line "front <pid>" or "front unknown", then a line
// "windows unknown" or the rows of key-focus-parse. A bad line is a usage error.
func parseFocusRead(_ text: String) -> (front: pid_t?, windows: [WindowInfo]?, displays: [CGRect]) {
    let lines = text.split(separator: "\n", maxSplits: 1, omittingEmptySubsequences: false)
    let words = lines[0].split(separator: " ", omittingEmptySubsequences: false).map(String.init)
    guard words.count == 2, words[0] == "front" else { usage("bad front line: \(lines[0])") }
    let front = words[1] == "unknown" ? nil : parsePid(words[1])
    let rest = lines.count == 2 ? String(lines[1]) : ""
    if rest.trimmingCharacters(in: .newlines) == "windows unknown" { return (front, nil, []) }
    let (windows, displays) = parseWindowRows(rest)
    return (front, windows, displays)
}

enum Input {
    case key(down: CGEvent, up: CGEvent)
    case click(tool: String, x: Double, y: Double, right: Bool)
    case clickAt(tool: String, point: CGPoint, window: CGRect)
    case drag(tool: String, from: CGPoint, to: CGPoint, holdMs: Int)
}

// What ended a drag early. It waits in this form until the button is up.
struct DragFault {
    let code: Int32
    let message: String
}

let stopSignals = [SIGTERM, SIGINT, SIGHUP]

// The handler sets this, and a drag reads it between steps.
var stopSignal: sig_atomic_t = 0

// A held button must not outlive this process. A signal only sets the flag, so the
// drag still releases. A reader that goes away must not end the process either.
// Only SIGKILL can leave the button down, and the hold cap bounds every other run.
func catchStopSignals() {
    signal(SIGPIPE, SIG_IGN)
    for number in stopSignals {
        signal(number) { stopSignal = $0 }
    }
}

// A held key must not outlive this process either. The signals wait until the body
// ends, and then they act as usual. key and type install no handler, so the default
// action ends the process at the unblock.
func holdingStopSignals(_ body: () -> Void) {
    var stop = sigset_t()
    sigemptyset(&stop)
    for number in stopSignals { sigaddset(&stop, number) }
    var before = sigset_t()
    sigprocmask(SIG_BLOCK, &stop, &before)
    body()
    sigprocmask(SIG_SETMASK, &before, nil)
}

func stopFault() -> DragFault? {
    stopSignal == 0 ? nil : DragFault(code: Exit.error, message: "stopped by signal \(stopSignal)")
}

// A short step toward the end, the midpoint, the end. On a short drag the first
// step stops at the midpoint, so the steps never go backward.
func dragSteps(_ from: CGPoint, _ to: CGPoint) -> [CGPoint] {
    let dx = to.x - from.x
    let dy = to.y - from.y
    let first = min(0.5, dragFirstStep / max(hypot(dx, dy), 1))
    return [first, 0.5, 1].map {
        CGPoint(x: (from.x + dx * $0).rounded(), y: (from.y + dy * $0).rounded())
    }
}

// The only path to the system's input. The code that posts is nested here, so no
// other code can reach it, and the guard is the first statement. Call this once
// for each key, click or drag. The up event of a key stays with its down event,
// because a lone down would leave the key held. The same rule holds for a drag.
func postGuarded(_ pid: pid_t, _ input: Input) {
    // By pid, so a key can land only in that process. test/gate/README.md has the live
    // runs under Key delivery.
    func deliver(_ event: CGEvent) {
        event.postToPid(pid)
    }
    func deliverClick(_ tool: String, _ point: CGPoint, right: Bool) {
        let status = runTool(
            tool, ["\(right ? "rc" : "c"):\(clickCoordinate(point.x)),\(clickCoordinate(point.y))"],
            limit: clickLimit)
        if status != 0 { die(Exit.error, "cliclick exited \(status)") }
    }
    func deliverDrag(_ tool: String, _ from: CGPoint, _ to: CGPoint, holdMs: Int) {
        func send(_ verb: String, _ point: CGPoint) -> ToolRun {
            runLimited(
                tool, ["\(verb):\(clickCoordinate(point.x)),\(clickCoordinate(point.y))"],
                limit: clickLimit)
        }
        func sendFault(_ verb: String, _ run: ToolRun) -> DragFault? {
            run.failure.map { DragFault(code: Exit.error, message: "cliclick \(verb): \($0)") }
        }
        // A signal to the process group also stops lsappinfo, and that reads as
        // unknown, so the signal comes first.
        func focusLost() -> DragFault? {
            let fault = focusFault(pid)
            return stopFault() ?? fault.map { DragFault(code: Exit.focusGuard, message: $0) }
        }
        // This runs with the button down. It must never call die, or the release
        // below would not run.
        func moveAndHold() -> DragFault? {
            for point in dragSteps(from, to) {
                usleep(dragStepGap)
                if let fault = stopFault() ?? focusLost() { return fault }
                if let fault = sendFault("dm", send("dm", point)) { return fault }
            }
            // Swift buffers a pipe or a file, and the reader waits for this line.
            print("held \(Int(to.x)),\(Int(to.y))")
            fflush(stdout)
            var heldMs = 0
            while heldMs < holdMs {
                let slice = min(dragHoldSliceMs, holdMs - heldMs)
                usleep(useconds_t(slice) * 1000)
                heldMs += slice
                if let fault = stopFault() { return fault }
                if heldMs % dragFrontCheckMs == 0, let fault = focusLost() { return fault }
            }
            return nil
        }

        catchStopSignals()
        let down = send("dd", from)
        // A tool that never started pressed nothing, so there is nothing to release.
        if case .notStarted = down, let failure = down.failure {
            die(Exit.error, "cliclick dd: \(failure)")
        }
        // A dd that failed or timed out may still have pressed the button.
        let fault = sendFault("dd", down) ?? moveAndHold()
        // A signal to the process group can kill the first du, so it gets a second try.
        if sendFault("du", send("du", to)) != nil, let last = sendFault("du", send("du", to)) {
            let cause = fault.map { ", after: \($0.message)" } ?? ""
            die(Exit.error, "\(last.message), the button may be down\(cause)")
        }
        print("released")
        fflush(stdout)
        if let fault { die(fault.code, fault.message) }
    }

    requireFront(pid)
    switch input {
    case .key(let down, let up):
        if let fault = keyFocusFault(pid, in: onScreenWindows(), displays: activeDisplays()) {
            die(Exit.focusGuard, fault)
        }
        holdingStopSignals {
            deliver(down)
            usleep(keyHold)
            deliver(up)
        }
    case .click(let tool, let x, let y, let right):
        deliverClick(tool, clickTarget(pid, x, y), right: right)
    case .clickAt(let tool, let point, let window):
        let checked = checkedPoint(
            pid, point, in: onScreenWindows(), displays: activeDisplays(), matchWindow: window)
        deliverClick(tool, checked, right: false)
    case .drag(let tool, let from, let to, let holdMs):
        let start = clickTarget(pid, from.x, from.y)
        let end = clickTarget(pid, to.x, to.y)
        deliverDrag(tool, start, end, holdMs: holdMs)
    }
}

func keyEvents(code: CGKeyCode, flags: CGEventFlags, text: [UInt16] = []) -> Input {
    // A private source keeps out modifiers that the person holds down.
    guard let source = CGEventSource(stateID: .privateState),
        let down = CGEvent(keyboardEventSource: source, virtualKey: code, keyDown: true),
        let up = CGEvent(keyboardEventSource: source, virtualKey: code, keyDown: false)
    else { die(Exit.error, "cannot make a key event") }
    for event in [down, up] {
        event.flags = flags
        if !text.isEmpty {
            event.keyboardSetUnicodeString(stringLength: text.count, unicodeString: text)
        }
    }
    return .key(down: down, up: up)
}

// MARK: - Windows

struct WindowInfo {
    let id: CGWindowID
    let owner: pid_t
    let layer: Int
    let bounds: CGRect
    let onScreen: Bool
    // The window named Cursor of the owner named Window Server (read live on 2026-11-09).
    // The window name needs Screen Recording, and with no name this is false, so a click
    // refuses.
    let isCursor: Bool
}

func windowList(_ options: CGWindowListOption) -> [WindowInfo]? {
    guard let rows = CGWindowListCopyWindowInfo(options, kCGNullWindowID) as? [[String: Any]]
    else { return nil }
    return rows.compactMap { row in
        guard let id = row[kCGWindowNumber as String] as? CGWindowID,
            let owner = row[kCGWindowOwnerPID as String] as? pid_t,
            let layer = row[kCGWindowLayer as String] as? Int,
            let boundsRow = row[kCGWindowBounds as String] as? NSDictionary,
            let bounds = CGRect(dictionaryRepresentation: boundsRow)
        else { return nil }
        return WindowInfo(
            id: id, owner: owner, layer: layer, bounds: bounds,
            onScreen: row[kCGWindowIsOnscreen as String] as? Bool ?? false,
            isCursor: row[kCGWindowOwnerName as String] as? String == "Window Server"
                && row[kCGWindowName as String] as? String == "Cursor")
    }
}

// On-screen windows come first, front to back. Only that list has a stated order.
func windowsOf(_ pid: pid_t) -> [WindowInfo] {
    guard let onScreen = windowList(.optionOnScreenOnly), let all = windowList(.optionAll) else {
        die(Exit.error, "no window list")
    }
    let shown = Set(onScreen.map(\.id))
    return (onScreen + all.filter { !shown.contains($0.id) }).filter { $0.owner == pid }
}

func displayAt(_ point: CGPoint) -> CGDirectDisplayID? {
    var found: UInt32 = 0
    var hit = CGDirectDisplayID(0)
    guard CGGetDisplaysWithPoint(point, 1, &hit, &found) == .success, found > 0 else { return nil }
    return hit
}

func displayScale(_ bounds: CGRect) -> Double {
    let display = displayAt(CGPoint(x: bounds.midX, y: bounds.midY)) ?? CGMainDisplayID()
    guard let mode = CGDisplayCopyDisplayMode(display), mode.width > 0 else { return 1 }
    return Double(mode.pixelWidth) / Double(mode.width)
}

// Window points are relative to the pid's front window.
func clickTarget(_ pid: pid_t, _ x: Double, _ y: Double) -> CGPoint {
    let all = onScreenWindows()
    guard let window = all.first(where: { $0.layer == 0 && $0.owner == pid }) else {
        die(Exit.error, "pid \(pid) has no on-screen window")
    }
    if x >= window.bounds.width || y >= window.bounds.height {
        die(Exit.error, "\(x),\(y) is outside window \(window.id)")
    }
    return checkedPoint(
        pid, CGPoint(x: window.bounds.minX + x, y: window.bounds.minY + y), in: all,
        displays: activeDisplays())
}

// The refusal of a guard, and a fault of the wait of activate, when the list cannot be read.
let noWindowListFault = "focus guard: no window list"

func onScreenWindows() -> [WindowInfo] {
    guard let all = windowList(.optionOnScreenOnly) else {
        die(Exit.focusGuard, noWindowListFault)
    }
    return all
}

// AX and the window list can differ by a fraction of a point on a scaled display.
func sameFrame(_ a: CGRect, _ b: CGRect) -> Bool {
    [a.minX - b.minX, a.minY - b.minY, a.width - b.width, a.height - b.height]
        .allSatisfy { abs($0) <= 1 }
}

// checkedPoint takes a point in screen points. The point must show the pid in layer 0,
// and no window of another pid may sit above it. Menus and pop-ups of the pid sit above
// layer 0, so they do not count. Two windows of another pid pass, see passesClick. With
// matchWindow, the top window must also have the frame of the window that holds the
// match. A second window of the same pid can cover the match, and the click would land
// in that window. A window list has no element to compare, so a second window with the
// same frame passes.
func checkedPoint(
    _ pid: pid_t, _ screen: CGPoint, in all: [WindowInfo], displays: [CGRect],
    matchWindow: CGRect? = nil
) -> CGPoint {
    let point = CGPoint(x: screen.x.rounded(.down), y: screen.y.rounded(.down))
    guard let top = all.first(where: { $0.layer == 0 && $0.bounds.contains(point) }) else {
        die(Exit.focusGuard, "focus guard: no window at \(point.x),\(point.y)")
    }
    if top.owner != pid {
        die(Exit.focusGuard, "focus guard: top window at \(point.x),\(point.y) is pid \(top.owner)")
    }
    if let matchWindow, !sameFrame(top.bounds, matchWindow) {
        die(
            Exit.focusGuard,
            "focus guard: top window at \(point.x),\(point.y) is window \(top.id), not the window of the match")
    }
    let atPoint = displays.filter { $0.contains(point) }
    let above = all.first {
        $0.layer > 0 && $0.owner != pid && $0.bounds.contains(point)
            && !passesClick($0, displaysAtPoint: atPoint)
    }
    if let above {
        die(
            Exit.focusGuard,
            "focus guard: pid \(above.owner) has layer \(above.layer) over \(point.x),\(point.y)")
    }
    return point
}

// A click lands at a point of the screen, not in a pid, so it has no second wall as a key
// has, and it passes fewer windows than takesNoKey. The Cursor window of WindowServer takes
// no click. It is on screen at the mouse at some times only, so it can sit on a point that
// an earlier click left the mouse on (#110). Every other window in its layer refuses, such
// as StatusIndicator. A window that covers each display at the point, such as the Dock on
// this macOS, would refuse every click. Two displays at one point mirror each other (from
// general knowledge), so a window that covers only the smaller one refuses.
func passesClick(_ window: WindowInfo, displaysAtPoint: [CGRect]) -> Bool {
    (window.layer == cursorLayer && window.isCursor)
        || (!displaysAtPoint.isEmpty && displaysAtPoint.allSatisfy { window.bounds.contains($0) })
}

// cliclick reads a bare negative number as relative to the mouse, so an absolute
// one on a display left of the main display needs "=".
func clickCoordinate(_ value: CGFloat) -> String {
    let whole = Int(value)
    return whole < 0 ? "=\(whole)" : "\(whole)"
}

// A make shell can have a short PATH, so the two Homebrew folders come after it.
func cliclickPath() -> String? {
    let path = ProcessInfo.processInfo.environment["PATH"] ?? ""
    let folders = path.split(separator: ":").map(String.init) + ["/opt/homebrew/bin", "/usr/local/bin"]
    return folders.map { $0 + "/cliclick" }.first { FileManager.default.isExecutableFile(atPath: $0) }
}

func findCliclick() -> String {
    guard let tool = cliclickPath() else {
        die(Exit.error, "cliclick not found in PATH, /opt/homebrew/bin or /usr/local/bin")
    }
    return tool
}

enum ToolRun {
    case exited(Int32)
    case timedOut(TimeInterval)
    case notStarted(String)

    // nil on exit 0.
    var failure: String? {
        switch self {
        case .exited(0): return nil
        case .exited(let status): return "exited \(status)"
        case .timedOut(let limit): return "took more than \(Int(limit)) s"
        case .notStarted(let reason): return "cannot run: \(reason)"
        }
    }
}

// This never exits, for a caller that must clean up after a failure. Output past the
// size of a pipe stops the tool, so a tool for a stdout pipe prints a short answer.
func runLimited(
    _ path: String, _ args: [String], limit: TimeInterval, stdout: Pipe? = nil
) -> ToolRun {
    let tool = Process()
    tool.executableURL = URL(fileURLWithPath: path)
    tool.arguments = args
    if let stdout { tool.standardOutput = stdout }
    let done = DispatchSemaphore(value: 0)
    tool.terminationHandler = { _ in done.signal() }
    do {
        try tool.run()
    } catch {
        return .notStarted("\(error)")
    }
    if done.wait(timeout: .now() + limit) == .timedOut {
        tool.terminate()
        if done.wait(timeout: .now() + toolKillWait) == .timedOut {
            kill(tool.processIdentifier, SIGKILL)
        }
        return .timedOut(limit)
    }
    return .exited(tool.terminationStatus)
}

func runTool(_ path: String, _ args: [String], limit: TimeInterval) -> Int32 {
    let run = runLimited(path, args, limit: limit)
    if case .exited(let status) = run { return status }
    die(Exit.error, "\(path) \(run.failure ?? "failed")")
}

// MARK: - Accessibility tree

let matchedAttributes = ["AXTitle", "AXDescription", "AXValue", "AXHelp"]

struct Match<Node> {
    let element: Node
    let role: String
    let depth: Int
    let texts: [(name: String, text: String)]
    let frame: String?
    let window: Node?  // The window or sheet that holds the match.
}

// The reads of one tree. The walk of a pid and tree-parse share walkTree, so tree-parse
// tests the rules of the real walk on a tree that is given.
struct TreeReads<Node: Hashable> {
    let role: (Node) -> String
    let texts: (Node) -> [(name: String, text: String)]
    let frame: (Node) -> String?
    let children: (Node) -> [Node]
}

func attr(_ element: AXUIElement, _ name: String) -> AnyObject? {
    var value: AnyObject?
    AXUIElementCopyAttributeValue(element, name as CFString, &value)
    return value
}

// AXValue of a checkbox or a slider is a number.
func attrText(_ element: AXUIElement, _ name: String) -> String? {
    switch attr(element, name) {
    case let text as String: return text
    case let number as NSNumber: return number.stringValue
    default: return nil
    }
}

func oneLine(_ text: String) -> String {
    text.replacingOccurrences(of: "\\", with: "\\\\")
        .replacingOccurrences(of: "\n", with: "\\n")
        .replacingOccurrences(of: "\r", with: "\\r")
}

// Screen points, the same space as the bounds from `windows`. Some elements have
// no position or size.
func frameRect(_ element: AXUIElement) -> CGRect? {
    guard let position = attr(element, "AXPosition"), let size = attr(element, "AXSize"),
        CFGetTypeID(position) == AXValueGetTypeID(), CFGetTypeID(size) == AXValueGetTypeID()
    else { return nil }
    var origin = CGPoint.zero
    var extent = CGSize.zero
    guard AXValueGetValue(position as! AXValue, .cgPoint, &origin),
        AXValueGetValue(size as! AXValue, .cgSize, &extent)
    else { return nil }
    return CGRect(origin: origin, size: extent)
}

// An app can send a value that is no whole number.
func frameText(_ element: AXUIElement) -> String? {
    guard let frame = frameRect(element) else { return nil }
    let parts = [frame.minX, frame.minY, frame.width, frame.height].compactMap {
        Int(exactly: $0.rounded())
    }
    return parts.count == 4 ? "frame=" + parts.map(String.init).joined(separator: ",") : nil
}

// A failed role read means that AX cannot reach the pid. That is an error, not "no
// match": the pid is gone, has no UI, or this process has no Accessibility grant.
func axApp(_ pid: pid_t) -> AXUIElement {
    let app = AXUIElementCreateApplication(pid)
    var role: AnyObject?
    let status = AXUIElementCopyAttributeValue(app, kAXRoleAttribute as CFString, &role)
    if status != .success { die(Exit.error, "no AX application for pid \(pid): AXError \(status.rawValue)") }
    return app
}

func search(_ pid: pid_t, _ selector: Selector) -> [Match<AXUIElement>] {
    let app = axApp(pid)
    AXUIElementSetAttributeValue(app, "AXManualAccessibility" as CFString, kCFBooleanTrue)
    Thread.sleep(forTimeInterval: manualAccessibilityWait)

    var root = app
    if selector.menu {
        guard let bar = attr(app, kAXMenuBarAttribute) else {
            die(Exit.error, "pid \(pid) has no AXMenuBar")
        }
        root = bar as! AXUIElement
    }

    let reads = TreeReads<AXUIElement>(
        role: { attrText($0, "AXRole") ?? "" },
        texts: { element in
            matchedAttributes.compactMap { name in
                attrText(element, name).flatMap { $0.isEmpty ? nil : (name: name, text: $0) }
            }
        },
        frame: frameText,
        children: { attr($0, "AXChildren") as? [AXUIElement] ?? [] })
    return walkTree(root, selector, reads)
}

// walkTree returns the matches of a select in walk order. With --outer, a match inside
// another match with the same texts does not count: a copy. On Chrome 158 each tab-group
// header is an AXTabGroup with a second AXTabGroup inside it, with the same title, so a
// press of the header would otherwise stop with 2 matches (#205). Two headers side by
// side, or a match inside a match with other texts, still give 2 matches, so the rule never
// picks between two controls.
func walkTree<Node: Hashable>(_ root: Node, _ selector: Selector, _ reads: TreeReads<Node>) -> [Match<Node>] {
    var matches = [Match<Node>]()
    var nodes = 0
    // The tree can hold a cycle. A window of a test app on this macOS read as the
    // application itself, so the application was its own child.
    var seen = Set<Node>()
    // outerTexts are the texts of the nearest match that holds the node, kept with --outer.
    func walk(_ element: Node, _ depth: Int, _ parentWindow: Node?, _ outerTexts: [(name: String, text: String)]?) {
        if !seen.insert(element).inserted { return }
        nodes += 1
        if depth > maxWalkDepth || nodes > maxWalkNodes { return }
        let role = reads.role(element)
        // The windows search skips the menu bar, which is a child of the application, so a
        // name that is also a menu item does not count as a second match.
        if role == "AXMenuBar" && !selector.menu { return }
        let window = role == "AXWindow" || role == "AXSheet" ? element : parentWindow
        var holder = outerTexts
        if selector.role == nil || selector.role == role {
            let texts = reads.texts(element)
            let named = selector.name.map { needle in
                texts.contains { $0.text.lowercased().hasPrefix(needle) }
            }
            let holds = selector.contains.map { needle in
                texts.contains { $0.text.lowercased().contains(needle) }
            }
            if (named ?? true) && (holds ?? true) {
                let copy = outerTexts.map { $0.elementsEqual(texts) { $0 == $1 } } ?? false
                if !copy {
                    matches.append(
                        Match(
                            element: element, role: role, depth: depth, texts: texts,
                            frame: reads.frame(element), window: window))
                }
                if selector.outer { holder = texts }
            }
        }
        for child in reads.children(element) {
            walk(child, depth + 1, window, holder)
        }
    }
    walk(root, 0, nil, nil)
    if nodes > maxWalkNodes {
        fputs("uidrive: walk stopped at \(maxWalkNodes) nodes\n", stderr)
        // Exit 4 is the proof that a tab or the bar is gone, and this walk did not see it all.
        if matches.isEmpty { die(Exit.error, "no match, but the walk did not finish") }
    }
    if matches.isEmpty { die(Exit.noMatch, "no match in \(nodes) nodes") }
    return matches
}

// The tree of tree-parse: one node on each line in walk order, "<depth> <role>", then a
// space and the AXTitle of the node, if it has one. The first line is the root at depth 0,
// and each line is at most one deeper than the line before. Empty lines do not count, and
// a bad line is a usage error. A node is its number in that order.
func parseTree(_ text: String) -> TreeReads<Int> {
    var roles = [String]()
    var titles = [String]()
    var children = [[Int]]()
    var path = [Int]()  // The last node at each depth.
    for line in text.split(separator: "\n").map(String.init) {
        let words = line.split(separator: " ", maxSplits: 2, omittingEmptySubsequences: false).map(String.init)
        guard words.count >= 2, let depth = Int(words[0]), !words[1].isEmpty,
            depth >= 0, depth <= path.count, depth > 0 || roles.isEmpty
        else { usage("bad tree line: \(line)") }
        let node = roles.count
        roles.append(words[1])
        titles.append(words.count == 3 ? words[2] : "")
        children.append([])
        if depth > 0 { children[path[depth - 1]].append(node) }
        path = Array(path.prefix(depth)) + [node]
    }
    if roles.isEmpty { usage("empty tree") }
    return TreeReads<Int>(
        role: { roles[$0] },
        texts: { titles[$0].isEmpty ? [] : [(name: "AXTitle", text: titles[$0])] },
        frame: { _ in nil },
        children: { children[$0] })
}

func describe<Node>(_ match: Match<Node>, clip: Int?) -> String {
    let texts = match.texts.map { item -> String in
        let text = clip.map { String(item.text.prefix($0)) } ?? item.text
        return "\(item.name)=\"\(oneLine(text))\""
    }
    let fields = ["role=\(match.role)", "depth=\(match.depth)"] + texts
    return (fields + [match.frame].compactMap { $0 }).joined(separator: " ")
}

func pressAction(_ selector: Selector) -> String { selector.action ?? "AXPress" }

// pressLine is the output of press, and of tree-parse, which acts on nothing.
func pressLine<Node>(_ match: Match<Node>, _ selector: Selector) -> String {
    "\(pressAction(selector)) \(describe(match, clip: listClip))"
}

func pick<Node>(_ matches: [Match<Node>], _ selector: Selector) -> Match<Node> {
    if let index = selector.index {
        if index >= matches.count { die(Exit.noMatch, "index \(index) of \(matches.count) matches") }
        return matches[index]
    }
    if matches.count > 1 {
        for (index, match) in matches.enumerated() {
            fputs("[\(index)] \(describe(match, clip: listClip))\n", stderr)
        }
        die(Exit.manyMatches, "\(matches.count) matches, use --index")
    }
    return matches[0]
}

// MARK: - Commands

// defaultBrowser returns the bundle id of the app that opens an http link, or "none".
// It only reads the setting. The address is never opened.
func defaultBrowser() -> String {
    guard let url = URL(string: "http://example.invalid/"),
        let app = NSWorkspace.shared.urlForApplication(toOpen: url),
        let id = Bundle(url: app)?.bundleIdentifier,
        !id.isEmpty
    else { return "none" }
    return id
}

func printCheck() {
    let session = CGSessionCopyCurrentDictionary() as? [String: Any]
    let locked =
        session == nil || session?["CGSSessionScreenIsLocked"] as? Bool == true
        || session?["kCGSSessionOnConsoleKey"] as? Bool == false
    // Both calls only read the state. The forms that ask the person must not be
    // used here: a prompt would stop a run with nobody at the computer.
    print("accessibility=\(AXIsProcessTrusted())")
    print("screen_recording=\(CGPreflightScreenCaptureAccess())")
    print("screen_locked=\(locked)")
    print("cliclick=\(cliclickPath() != nil)")
    print("front_known=\(frontPid() != nil)")
    print("default_browser=\(defaultBrowser())")
}

func takeShot(_ pid: pid_t, _ png: String, _ id: CGWindowID?) {
    let owned = windowsOf(pid)
    let target: CGWindowID
    if let id {
        if !owned.contains(where: { $0.id == id }) {
            die(Exit.error, "window \(id) is not a window of pid \(pid)")
        }
        target = id
    } else {
        guard let window = owned.first(where: { $0.layer == 0 && $0.onScreen }) else {
            die(Exit.error, "pid \(pid) has no on-screen window")
        }
        target = window.id
    }
    // An old file must not pass the size check below after a failed capture. unlink
    // never removes a folder, and FileManager.removeItem removes it with its content.
    unlink(png)
    let status = runTool("/usr/sbin/screencapture", ["-l\(target)", "-o", "-x", png], limit: shotLimit)
    if status != 0 { die(Exit.error, "screencapture exited \(status)") }
    let size = (try? FileManager.default.attributesOfItem(atPath: png)[.size] as? Int) ?? 0
    if size == 0 { die(Exit.error, "screencapture wrote nothing to \(png)") }
    print(png)
}

func run(_ command: Command) {
    switch command {
    case .check:
        printCheck()
    case .front:
        guard let front = frontPid() else { die(Exit.focusGuard, "front unknown") }
        print(front)
    case .guardFront(let pid):
        requireFront(pid)
    case .list(let pid, let selector):
        let matches = search(pid, selector)
        if let index = selector.index {
            print("[\(index)] \(describe(pick(matches, selector), clip: listClip))")
        } else {
            for (index, match) in matches.enumerated() {
                print("[\(index)] \(describe(match, clip: listClip))")
            }
        }
    case .read(let pid, let selector):
        print(describe(pick(search(pid, selector), selector), clip: nil))
    case .press(let pid, let selector):
        let match = pick(search(pid, selector), selector)
        let action = pressAction(selector)
        let status = AXUIElementPerformAction(match.element, action as CFString)
        if status != .success { die(Exit.error, "\(action) failed: AXError \(status.rawValue)") }
        print(pressLine(match, selector))
    case .clickOn(let pid, let selector):
        let match = pick(search(pid, selector), selector)
        // The walk can take a while, so both frames come from this moment. A page can
        // show a button before its layout, so this is a miss that a retry can end, not an
        // error.
        guard let frame = frameRect(match.element), !frame.isEmpty else {
            die(Exit.noMatch, "the match has no frame: \(describe(match, clip: listClip))")
        }
        guard let window = match.window.flatMap(frameRect) else {
            die(Exit.error, "the match is in no window: \(describe(match, clip: listClip))")
        }
        postGuarded(
            pid,
            .clickAt(tool: findCliclick(), point: CGPoint(x: frame.midX, y: frame.midY), window: window))
        print("click-on \(describe(match, clip: listClip))")
    case .windows(let pid):
        for window in windowsOf(pid) {
            let b = window.bounds
            print(
                "id=\(window.id) x=\(b.minX) y=\(b.minY) w=\(b.width) h=\(b.height)"
                    + " scale=\(displayScale(b)) layer=\(window.layer) onscreen=\(window.onScreen)")
        }
    case .shot(let pid, let png, let id):
        takeShot(pid, png, id)
    case .activate(let pid):
        let start = DispatchTime.now()
        let status = AXUIElementSetAttributeValue(
            axApp(pid), kAXFrontmostAttribute as CFString, kCFBooleanTrue)
        if status != .success { die(Exit.error, "AXFrontmost failed: AXError \(status.rawValue)") }
        awaitKeyFocus(pid, gap: activateGap, since: start) { _ in
            keyReadFault(
                pid, front: frontPid(), windows: windowList(.optionOnScreenOnly), displays: activeDisplays())
        }
    case .key(let pid, let key):
        postGuarded(pid, keyEvents(code: key.code, flags: key.flags))
        usleep(keyGap)
    case .type(let pid, let scalars):
        for scalar in scalars {
            let text = Array(String(scalar).utf16)
            postGuarded(pid, keyEvents(code: 0, flags: [], text: text))
            usleep(keyGap)
        }
    case .click(let pid, let x, let y, let right):
        postGuarded(pid, .click(tool: findCliclick(), x: x, y: y, right: right))
    case .drag(let pid, let from, let to, let holdMs):
        postGuarded(pid, .drag(tool: findCliclick(), from: from, to: to, holdMs: holdMs))
    }
}

let arguments = Array(CommandLine.arguments.dropFirst())
if arguments.first == "usage-check" {
    _ = parse(Array(arguments.dropFirst()))
    exit(0)
}
if arguments.first == "front-parse" {
    if arguments.count != 4 { usage("wrong arguments for front-parse") }
    let front = parseFrontASN(arguments[1]).flatMap { parseFrontPid(asn: $0, info: arguments[2]) }
    if let fault = frontFault(front: front, parsePid(arguments[3])) { die(Exit.focusGuard, fault) }
    exit(0)
}
if arguments.first == "key-focus-parse" {
    if arguments.count != 3 { usage("wrong arguments for key-focus-parse") }
    let (windows, displays) = parseWindowRows(arguments[2])
    if let fault = keyFocusFault(parsePid(arguments[1]), in: windows, displays: displays) {
        die(Exit.focusGuard, fault)
    }
    exit(0)
}
if arguments.first == "click-point-parse" {
    if !(5...6).contains(arguments.count) { usage("wrong arguments for click-point-parse") }
    let pid = parsePid(arguments[1])
    let point = CGPoint(x: parseScreenPoint(arguments[2]), y: parseScreenPoint(arguments[3]))
    let (windows, displays) = parseWindowRows(arguments[4])
    let match = arguments.count == 6 ? parseMatchFrame(arguments[5]) : nil
    _ = checkedPoint(pid, point, in: windows, displays: displays, matchWindow: match)
    exit(0)
}
// tree-parse parses its select as the select of a press, so each rule of press applies.
if arguments.first == "tree-parse" {
    if arguments.count < 3 { usage("wrong arguments for tree-parse") }
    let reads = parseTree(arguments[1])
    guard case .press(_, let selector) = parse(["press", "1"] + arguments.dropFirst(2)) else {
        usage("tree-parse needs a select")
    }
    if selector.menu { usage("--menu is not for tree-parse") }
    print(pressLine(pick(walkTree(0, selector, reads), selector), selector))
    exit(0)
}
if arguments.first == "activate-parse" {
    if arguments.count < 3 { usage("wrong arguments for activate-parse") }
    let pid = parsePid(arguments[1])
    let reads = arguments.dropFirst(2).map(parseFocusRead)
    awaitKeyFocus(pid, gap: 0, since: DispatchTime.now()) { n in
        let read = reads[min(n, reads.count) - 1]
        return keyReadFault(pid, front: read.front, windows: read.windows, displays: read.displays)
    }
    exit(0)
}
run(parse(arguments))
