#!/usr/bin/env python3
"""Spike of 2026-11-04 for the gate harness (spec 17.1, "Gate runs").

It proves that a subagent can run real Google Chrome beside the user's real
Chrome, with no automation flag and no person:

  1. Setup run: --user-data-dir, a CDP pipe, Load unpacked by file dialog.
     Extensions.loadUnpacked is not used: that load lasts for one session.
  2. Proof run: CFFIXED_USER_HOME only, with --profile-directory as the sole flag.
  3. The worker starts on onStartup, connects to a native host, and attaches
     the debugger. ax_press presses Cancel on the debugger bar.

Run: python3 -I research/scratch_chrome_spike.py <empty work dir> <ax_press binary>
CAUTION: the setup run takes the keyboard focus for about 5 seconds.
It stops by pid only. It never sends a quit to "Google Chrome" by name.
"""
import base64, hashlib, json, os, pathlib, signal, subprocess, sys, time

CHROME = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
work, ax = pathlib.Path(sys.argv[1]).resolve(), sys.argv[2]
home = work / "home"
data = home / "Library/Application Support/Google/Chrome"
ext, log, stamp = work / "ext", work / "port.log", work / "host.log"
data.mkdir(parents=True)
ext.mkdir()
(data / "First Run").touch()  # No first-run dialog, and no flag for it.


def real_chrome():
    out = subprocess.run(["pgrep", "-x", "Google Chrome"], capture_output=True, text=True).stdout
    return set(out.split())


def osa(script):
    return subprocess.run(["osascript", "-e", script], capture_output=True, text=True).stdout.strip()


before = real_chrome()

# A fixed extension ID from a throwaway key. The key stays in the work dir.
subprocess.run(["openssl", "genrsa", "-out", str(work / "k.pem"), "2048"], check=True, capture_output=True)
der = subprocess.run(["openssl", "rsa", "-in", str(work / "k.pem"), "-pubout", "-outform", "DER"],
                     check=True, capture_output=True).stdout
ext_id = "".join(chr(97 + int(c, 16)) for c in hashlib.sha256(der).hexdigest()[:32])
(ext / "manifest.json").write_text(json.dumps({
    "manifest_version": 3, "name": "spike", "version": "1", "key": base64.b64encode(der).decode(),
    "permissions": ["nativeMessaging", "debugger", "tabs"],
    "background": {"service_worker": "w.js"}}))
(ext / "w.js").write_text("""
const port = chrome.runtime.connectNative('lba.spike');
const say = (m) => port.postMessage({m});
chrome.debugger.onDetach.addListener((s, r) => say('detach:' + r));
chrome.runtime.onStartup.addListener(async () => {
  say('startup');
  const t = await chrome.tabs.create({url: 'data:text/html,spike'});
  await chrome.debugger.attach({tabId: t.id}, '1.3');
  say('attached');
});
""")
host = work / "host.sh"
host.write_text(f'#!/bin/sh\necho "argv=$* parent=$(ps -o command= -p $PPID)" >> "{stamp}"\ncat >> "{log}"\n')
host.chmod(0o755)
(data / "NativeMessagingHosts").mkdir()
(data / "NativeMessagingHosts/lba.spike.json").write_text(json.dumps({
    "name": "lba.spike", "description": "spike", "path": str(host), "type": "stdio",
    "allowed_origins": [f"chrome-extension://{ext_id}/"]}))

# Setup run. These flags stay in test code. The lba binary never uses them.
r_in, w_in = os.pipe()
r_out, w_out = os.pipe()
fds = {name: os.dup2(fd, target) for name, fd, target in
       (("child_in", r_in, 50), ("child_out", w_out, 51), ("w", w_in, 52), ("r", r_out, 53))}


def child_setup():
    os.dup2(50, 3)
    os.dup2(51, 4)


setup = subprocess.Popen(
    [CHROME, f"--user-data-dir={data}", "--remote-debugging-pipe", "--enable-unsafe-extension-debugging", "about:blank"],
    preexec_fn=child_setup, close_fds=False, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
os.close(50)
os.close(51)
os.set_blocking(53, False)
buf = b""


def send(msg):
    os.write(52, json.dumps(msg).encode() + b"\0")


def wait(msg_id, limit=20):
    global buf
    end = time.time() + limit
    while time.time() < end:
        try:
            buf += os.read(53, 65536)
        except BlockingIOError:
            time.sleep(0.05)
        while b"\0" in buf:
            raw, buf = buf.split(b"\0", 1)
            msg = json.loads(raw)
            if msg.get("id") == msg_id:
                return msg
    raise SystemExit(f"timeout on CDP call {msg_id}")


send({"id": 1, "method": "Target.createTarget", "params": {"url": "chrome://extensions"}})
target = wait(1)["result"]["targetId"]
send({"id": 2, "method": "Target.attachToTarget", "params": {"targetId": target, "flatten": True}})
session = wait(2)["result"]["sessionId"]
time.sleep(2)
send({"id": 3, "sessionId": session, "method": "Runtime.evaluate", "params": {
    "expression": "chrome.developerPrivate.updateProfileConfiguration({inDeveloperMode:true})", "awaitPromise": True}})
wait(3)
send({"id": 4, "sessionId": session, "method": "Runtime.evaluate", "params": {
    "expression": "chrome.developerPrivate.loadUnpacked({failQuietly:true}).then(()=>'ok',e=>String(e))",
    "awaitPromise": True, "userGesture": True}})
time.sleep(2)
osa(f'tell application "System Events" to set frontmost of (first process whose unix id is {setup.pid}) to true')
time.sleep(0.5)
front = osa('tell application "System Events" to get unix id of first process whose frontmost is true')
if front != str(setup.pid):  # Focus guard: send no key to another program.
    setup.terminate()
    raise SystemExit(f"focus guard: front pid {front}, want {setup.pid}")
osa(f'''tell application "System Events"
keystroke "g" using {{command down, shift down}}
delay 1
keystroke "{ext}"
delay 0.5
key code 36
delay 1
key code 36
end tell''')
print("load unpacked:", wait(4, 15)["result"]["result"]["value"])
time.sleep(2)

# Worker console by script, for G2.
send({"id": 5, "method": "Target.getTargets"})
workers = [t for t in wait(5)["result"]["targetInfos"]
           if t["type"] == "service_worker" and ext_id in t["url"]]
send({"id": 6, "method": "Target.attachToTarget", "params": {"targetId": workers[0]["targetId"], "flatten": True}})
worker = wait(6)["result"]["sessionId"]
send({"id": 7, "sessionId": worker, "method": "Runtime.evaluate", "params": {"expression": "chrome.runtime.id"}})
print("worker console reads own id:", wait(7)["result"]["result"]["value"] == ext_id)
send({"id": 8, "method": "Browser.close"})
wait(8, 5)
setup.wait(15)
stamp.unlink(missing_ok=True)
log.unlink(missing_ok=True)

# Proof run. CFFIXED_USER_HOME moves the default data folder with no flag.
proof = subprocess.Popen([CHROME, "--profile-directory=Default"], env=dict(os.environ, CFFIXED_USER_HOME=str(home)),
                         stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
time.sleep(10)
print("proof alive:", proof.poll() is None)
print("ps:", subprocess.run(["ps", "-o", "command=", "-p", str(proof.pid)], capture_output=True, text=True).stdout.strip())
print("scratch singleton:", (data / "SingletonLock").is_symlink())
print("host:", stamp.read_text().strip() if stamp.exists() else "NONE")
print("ax before:", subprocess.run([ax, str(proof.pid), "cancel"], capture_output=True, text=True).stdout.strip())
print("ax press:", subprocess.run([ax, str(proof.pid), "cancel", "press"], capture_output=True, text=True).stdout.strip().replace("\n", " "))
time.sleep(3)
print("ax after:", subprocess.run([ax, str(proof.pid), "cancel"], capture_output=True, text=True).stdout.strip())
proof.send_signal(signal.SIGTERM)  # By pid only.
proof.wait(15)
time.sleep(1)
print("port log:", [p for p in log.read_bytes().decode("latin-1").replace('"', " ").split() if ":" in p or p in ("startup", "attached")] if log.exists() else "NONE")
print("proof exit:", proof.returncode)
print("real Chrome pids unchanged:", before == real_chrome() - {str(setup.pid), str(proof.pid)})
