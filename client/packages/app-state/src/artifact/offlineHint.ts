// The browser's online flag is only a hint: on a home network without internet it says offline while the server
// beside you answers. An explicit Save, Send or Publish always tries once; what goes by itself tries on a local server.
import { isPrivateHost } from "../sources/hosts.ts";

function isLocalServer(baseUrl: string, pageUrl: string): boolean {
  try {
    return isPrivateHost(new URL(baseUrl || pageUrl).hostname);
  } catch {
    return false;
  }
}

/** Whether to ask the server now: explicit actions always try; automatic ones skip only for a far server the browser calls offline. */
export function mayTry(online: boolean, explicit: boolean, baseUrl: string, pageUrl = ""): boolean {
  return explicit || online || isLocalServer(baseUrl, pageUrl);
}
