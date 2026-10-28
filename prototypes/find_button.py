#!/usr/bin/env python3
"""Find a button/link in an app's accessibility tree and print its center point.

Usage: find_button.py <needle> [app_name] [max_depth]
  needle    case-insensitive substring matched against title/description/help
  app_name  process name (default: Google Chrome)
Prints matching elements:  ROLE 'name' center=(x,y) pos=(x,y) size=WxH
Exits 0 if at least one match, 1 if none.
"""
import subprocess
import sys

from ApplicationServices import (
    AXUIElementCreateApplication,
    AXUIElementCopyAttributeValue,
    AXUIElementSetAttributeValue,
    AXValueGetValue,
)

# AXValueType enum values (HIServices): 1 = CGPoint, 2 = CGSize
K_CGPOINT, K_CGSIZE = 1, 2


def ax(el, attr):
    err, val = AXUIElementCopyAttributeValue(el, attr, None)
    return val if err == 0 else None


def ax_point(el):
    val = ax(el, "AXPosition")
    if val is None:
        return None
    err, pt = AXValueGetValue(val, K_CGPOINT, None)
    if err != 0 or pt is None:
        return None
    return int(pt[0]), int(pt[1])


def ax_size(el):
    val = ax(el, "AXSize")
    if val is None:
        return None
    err, sz = AXValueGetValue(val, K_CGSIZE, None)
    if err != 0 or sz is None:
        return None
    return int(sz[0]), int(sz[1])


def name_of(el):
    for a in ("AXTitle", "AXDescription", "AXHelp", "AXLabel", "AXValue"):
        v = ax(el, a)
        if v:
            return str(v)
    return ""


def find(el, depth, max_depth, needle, hits):
    if depth > max_depth:
        return
    role = ax(el, "AXRole") or ""
    nm = name_of(el)
    if needle.lower() in nm.lower() and role in (
        "AXButton", "AXLink", "AXStaticText", "AXCell", "AXTextField",
        "AXCheckBox", "AXMenuItem", "AXRadioButton",
    ):
        p = ax_point(el)
        s = ax_size(el)
        if p is not None and s is not None:
            x, y = p
            w, h = s
            hits.append((depth, role, nm, x + w // 2, y + h // 2, x, y, w, h))
    for c in ax(el, "AXChildren") or []:
        find(c, depth + 1, max_depth, needle, hits)


def main():
    if len(sys.argv) < 2:
        print(__doc__)
        sys.exit(2)
    needle = sys.argv[1]
    app = sys.argv[2] if len(sys.argv) > 2 else "Google Chrome"
    max_depth = int(sys.argv[3]) if len(sys.argv) > 3 else 40
    out = subprocess.check_output(["pgrep", "-x", app]).decode().split()
    pid = int(out[0])
    top = AXUIElementCreateApplication(pid)
    # Chrome builds the web-content a11y tree only for AT clients that set this,
    # and does so asynchronously: wait until a web area with children appears.
    AXUIElementSetAttributeValue(top, "AXManualAccessibility", True)
    import time

    def web_area_ready(el, depth):
        if depth > 15:
            return False
        if (ax(el, "AXRole") == "AXWebArea"
                and (ax(el, "AXChildren") or [])):
            return True
        return any(web_area_ready(c, depth + 1)
                   for c in ax(el, "AXChildren") or [])

    for _ in range(30):
        if web_area_ready(top, 0):
            break
        time.sleep(0.5)
    hits = []
    find(top, 0, max_depth, needle, hits)
    for d, r, n, cx, cy, x, y, w, h in hits[:15]:
        print(f"{r} '{n}' center=({cx},{cy}) pos=({x},{y}) size={w}x{h}")
    if not hits:
        print("NO MATCH")
        sys.exit(1)


if __name__ == "__main__":
    main()
