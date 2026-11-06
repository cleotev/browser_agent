// ax_press: read or press a named button in one process, through the macOS
// Accessibility API. Spike of 2026-11-04 for the gate harness (spec 17.1).
// Build: swiftc -o ax_press research/ax_press.swift
// Run:   ax_press <pid> <needle> [press]
// It targets the pid, never the front window. AXManualAccessibility turns on
// the web-content tree in Chrome.
import ApplicationServices
import Foundation

let pid = pid_t(CommandLine.arguments[1])!
let needle = CommandLine.arguments[2].lowercased()
let press = CommandLine.arguments.count > 3
let app = AXUIElementCreateApplication(pid)
AXUIElementSetAttributeValue(app, "AXManualAccessibility" as CFString, kCFBooleanTrue)
Thread.sleep(forTimeInterval: 1.5)

func attr(_ e: AXUIElement, _ n: String) -> AnyObject? {
    var v: AnyObject?
    AXUIElementCopyAttributeValue(e, n as CFString, &v)
    return v
}

var button: AXUIElement?
var bar = [String]()
var nodes = 0
func walk(_ e: AXUIElement, _ depth: Int) {
    nodes += 1
    if depth > 40 || nodes > 60000 { return }
    let role = attr(e, "AXRole") as? String ?? ""
    let text = ["AXTitle", "AXDescription", "AXValue"].compactMap { attr(e, $0) as? String }.joined(separator: " ")
    if text.lowercased().contains("debugging this browser") { bar.append(text) }
    if role == "AXButton" && text.lowercased().hasPrefix(needle) { button = e }
    for c in attr(e, "AXChildren") as? [AXUIElement] ?? [] { walk(c, depth + 1) }
}
walk(app, 0)
print("nodes=\(nodes) bar=\(bar.first ?? "none") button=\(button != nil)")
if press, let b = button {
    print("press=\(AXUIElementPerformAction(b, "AXPress" as CFString).rawValue)")
}
