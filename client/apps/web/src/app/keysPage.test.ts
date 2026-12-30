import { afterEach, expect, it } from "vitest";
import { isKeysPath, onKeysPage } from "./keysPage.ts";

afterEach(() => {
  document.head.innerHTML = "";
  history.replaceState(null, "", "/");
});

it("shows keys only at the addresses their policy is sent for, also when the file came under another name", () => {
  document.head.innerHTML = '<meta name="cadenza-page" content="keys" />';
  for (const path of ["/settings/agent-keys", "/settings/agent-keys/", "/settings/agent-keys/kr_1"]) {
    history.replaceState(null, "", path);
    expect([path, onKeysPage()]).toEqual([path, true]);
  }
  const others = [
    "/keys-page",
    "/keys%2Dpage",
    "/%6Beys-page",
    "/keys-page/",
    "/KEYS-PAGE",
    "/Settings/Agent-Keys",
    "/settings/agent%2Dkeys",
    "/",
  ];
  for (const path of others) {
    history.replaceState(null, "", path);
    // Not such a page, so going to one loads it anew, with its policy (router.tsx).
    expect([path, onKeysPage(), isKeysPath(location.pathname)]).toEqual([path, false, false]);
  }
});
