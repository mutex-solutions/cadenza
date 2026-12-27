import type { Admin } from "@cadenza/app-transport/keysApi";

/** The strongest of the warnings: yes over unknown over no. A value that is none of the three counts as unknown. */
export function strongest(...warnings: Admin[]): Admin {
  if (warnings.includes("yes")) return "yes";
  return warnings.every((w) => w === "no") ? "no" : "unknown";
}
