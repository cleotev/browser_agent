// The M2.1 guard (spec 17.3, Guard): act runs only on loopback hosts. A leaf module,
// so that dispatch and the act handler use one rule.

import type { ProtocolError } from "./proto.js";

const LOOPBACK_HOSTS = ["localhost", "127.0.0.1", "[::1]"];

// The URL parser lowers the host case, gives an IPv6 host in brackets, and writes
// short IPv4 forms in full, so `127.1` counts as 127.0.0.1. Any port counts.
export function isLoopback(url: unknown): url is string {
  if (typeof url !== "string") return false;
  try {
    return LOOPBACK_HOSTS.includes(new URL(url).hostname);
  } catch {
    return false;
  }
}

export function siteNotAllowedError(): ProtocolError {
  return {
    code: "site_not_allowed",
    message: "act works only on local test pages in M2.1.",
    fix: "M2.1 acts only on local test pages.",
    source: "builtin",
  };
}
