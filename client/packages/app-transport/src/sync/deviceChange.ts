import type { Event as ChangeEvent } from "../api.gen.ts";

/** Device changes still reach listeners, but affect neither library nor inbox. */
export function deviceChange(kind: string): boolean {
  return kind === "device.changed" || kind === "device.signed_in";
}

/** The artifact of yours that you read on one of your devices, "" for any other change. What changed in it after e.at is still new. */
export function readArtifact(e: ChangeEvent): string {
  return e.kind === "device.changed" && e.ref?.startsWith("t_") ? e.ref : "";
}
