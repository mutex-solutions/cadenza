import { afterEach, expect, it, vi } from "vitest";
import { Toaster } from "@cadenza/ui-web";
import { notifyNeedsYou } from "./notifyNeedsYou.ts";

afterEach(() => vi.unstubAllGlobals());

it("rings again when more needs you on another server and the last notification of it is still there", () => {
  const shown = vi.fn();
  vi.stubGlobal("Notification", Object.assign(shown, { permission: "granted" }));
  vi.spyOn(document, "hidden", "get").mockReturnValue(true);
  notifyNeedsYou(new Toaster(), "Office", 2);
  expect(shown).toHaveBeenCalledWith("Cadenza", { body: "2 need you on Office", tag: "cadenza-source-Office", renotify: true });
});
