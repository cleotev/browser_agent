#!/usr/bin/env python3
"""Minimal Chrome DevTools Protocol (CDP) client for a local Chrome
started with --remote-debugging-port=9222 (see /Users/cleo/hermes/).

Usage:
  cdp.py targets                     list open tabs
  cdp.py eval <JS> [needle]          evaluate JS in a tab (returnByValue),
                                     needle selects the tab (url/title match)
  cdp.py open <url>                  create a new tab at url
  cdp.py shot <png-path> [needle]    capture the page as a PNG (real render)
  cdp.py click <JS> [needle]         <JS> returns an element or {x,y}; moves the
                                     mouse there and dispatches a real click
"""
import json
import sys
import urllib.request
import websocket

BASE = "http://127.0.0.1:9222"


def get(path):
    with urllib.request.urlopen(BASE + path) as r:
        return json.load(r)


def pages():
    return [t for t in get("/json") if t.get("type") == "page"]


def find_target(needle=None):
    ts = pages()
    if needle:
        for t in ts:
            if needle in (t.get("url", "") + " " + t.get("title", "")):
                return t
        raise SystemExit(f"no tab matching {needle!r} among: "
                         + ", ".join(t.get("url", "?") for t in ts))
    if not ts:
        raise SystemExit("no tabs open")
    return ts[0]


class CDP:
    def __init__(self, target):
        self.ws = websocket.create_connection(target["webSocketDebuggerUrl"],
                                              timeout=60)
        self._id = 0

    def send(self, method, params=None):
        self._id += 1
        self.ws.send(json.dumps({"id": self._id, "method": method,
                                 "params": params or {}}))
        while True:
            msg = json.loads(self.ws.recv())
            if msg.get("id") == self._id:
                if "error" in msg:
                    raise RuntimeError(f"{method}: {msg['error']}")
                return msg.get("result", {})

    def eval(self, expr):
        r = self.send("Runtime.evaluate",
                      {"expression": expr, "returnByValue": True,
                       "awaitPromise": True})
        if "exceptionDetails" in r:
            det = r["exceptionDetails"]
            desc = det.get("exception", {}).get("description", det)
            raise RuntimeError(f"JS exception: {desc}")
        return r.get("result", {}).get("value")

    def screenshot(self, path):
        r = self.send("Page.captureScreenshot", {"format": "png"})
        import base64
        with open(path, "wb") as f:
            f.write(base64.b64decode(r["data"]))

    def click(self, js):
        """js must return an element, or {x, y} in CSS px. Dispatches a
        real mouse press/release at the target (center of the element)."""
        r = self.eval(f"""(() => {{
          const t = ({js});
          if (!t) return null;
          const el = (t.nodeType ? t : null);
          const r2 = el ? el.getBoundingClientRect() : null;
          const x = r2 ? r2.x + r2.width / 2 : t.x;
          const y = r2 ? r2.y + r2.height / 2 : t.y;
          if (el) el.scrollIntoView({{block: 'center'}});
          return {{x, y, tag: el ? el.tagName : null}};
        }})()""")
        if not r:
            raise RuntimeError("click target not found")
        x, y = r["x"], r["y"]
        for ev in ("mouseMoved", "mousePressed", "mouseReleased"):
            self.send("Input.dispatchMouseEvent",
                      {"type": ev, "x": x, "y": y,
                       "button": "left", "clickCount": 1})
        return r

    def close(self):
        self.ws.close()


def main():
    if len(sys.argv) < 2:
        print(__doc__)
        sys.exit(2)
    cmd = sys.argv[1]
    if cmd == "targets":
        for t in pages():
            print(f"{t.get('title','?')}  |  {t.get('url','?')}  |  {t.get('id')}")
        return
    if cmd == "open":
        url = sys.argv[2]
        r = get("/json/new?formatted=" + urllib.parse.quote(url, safe=""))
        print(json.dumps(r, indent=2))
        return
    if cmd == "eval":
        expr = sys.argv[2]
        needle = sys.argv[3] if len(sys.argv) > 3 else None
        c = CDP(find_target(needle))
        try:
            print(repr(c.eval(expr)))
        finally:
            c.close()
        return
    if cmd == "click":
        expr = sys.argv[2]
        needle = sys.argv[3] if len(sys.argv) > 3 else None
        c = CDP(find_target(needle))
        try:
            print(json.dumps(c.click(expr)))
        finally:
            c.close()
        return
    if cmd == "shot":
        path = sys.argv[2]
        needle = sys.argv[3] if len(sys.argv) > 3 else None
        c = CDP(find_target(needle))
        try:
            c.screenshot(path)
            print(path)
        finally:
            c.close()
        return
    print(__doc__)
    sys.exit(2)


if __name__ == "__main__":
    import urllib.parse
    main()
