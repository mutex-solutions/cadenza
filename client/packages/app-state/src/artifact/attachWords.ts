// What the Attach row says, the same on the web and the phone.
import { fileSize } from "../fileSize.ts";
import { countFiles, MAX_FILES, type AttachedFile } from "./keptFiles.ts";

/** The most names in one sentence; the others are counted. */
const MOST_NAMES = 5;

/** "a.png", "a.png and b.png", "a.png, b.png and 7 more". */
function listed(names: readonly string[]): string {
  const more = names.length - MOST_NAMES;
  const all = more > 0 ? [...names.slice(0, MOST_NAMES), `${more} more`] : names;
  const last = all[all.length - 1] ?? "";
  return all.length > 1 ? `${all.slice(0, -1).join(", ")} and ${last}` : last;
}

export const attachWords = {
  attach: "Attach",
  list: "Attached files",
  clip: (count: number) => (count ? `Attach files, ${count} attached` : "Attach files"),
  drop: "Drop to attach",
  camera: "Take a photo or video",
  library: "Photos and videos",
  files: "Files",
  limits: "Pictures up to 25 MB, MP4 videos up to 500 MB, other files up to 25 MB.",
  remove: (name: string) => `Remove ${name}`,
  again: "Try again",
  againLabel: (name: string) => `Try again: ${name}`,
  addAgain: "Add again",
  addAgainLabel: (name: string) => `Add ${name} again`,
  goingUp: (name: string) => `Uploading ${name}`,
  removed: (name: string) => `${name} removed`,
  tooMany: (names: readonly string[]) =>
    `${listed(names)} ${names.length > 1 ? "weren't" : "wasn't"} added: you can attach up to ${MAX_FILES} files.`,
  /** Once a video is attached: its own data isn't taken out. */
  videos: "Videos keep the place and time they were filmed.",
  needsWords: "Write a few words to go with the files.",
  lost: (names: readonly string[]) =>
    `${names.join(", ")} didn't finish uploading. Add ${names.length === 1 ? "it" : "them"} again, or remove ${names.length === 1 ? "it" : "them"}.`,
  /** They were up, but a day went by before they were sent, and their bytes are not on the device any more. */
  late: (names: readonly string[]) =>
    `${names.join(", ")} waited more than a day and ${names.length === 1 ? "is" : "are"} no longer on the server. Add ${names.length === 1 ? "it" : "them"} again, or remove ${names.length === 1 ? "it" : "them"}.`,
  /** A server from before 0.3.8 would drop them. */
  notTogether: "This server can't send files with several answers together. Send the answer with files on its own, or remove the files.",
  notTogetherReview: "This server can't send files together with other queued answers. Send the queue first, then these files.",
};

/** The line under a file's name: "241 KB · ready", "8.0 MB · 62%". */
export function fileState(f: AttachedFile): string {
  const size = fileSize(f.size);
  switch (f.state) {
    case "ready":
      return `${size} · ready`;
    case "waits":
      return `${size} · waiting`;
    case "up":
      return `${size} · ${Math.round(f.part * 100)}%`;
    case "gone":
    case "failed":
      return "Not uploaded";
  }
}

/** Beside Attach: what Send waits for. Nothing when it waits for nothing. needsWords: the files can't go alone. */
export function attachNote(files: readonly AttachedFile[], needsWords: boolean): string | undefined {
  const up = files.filter((f) => f.state === "up").length;
  if (up) return `${countFiles(up)} still uploading`;
  if (files.length && needsWords) return attachWords.needsWords;
  const away = files.filter((f) => f.state === "waits" && f.why).length;
  if (away) return `${countFiles(away)} waiting for a connection`;
  return files.length >= MAX_FILES ? `You can attach up to ${MAX_FILES} files.` : undefined;
}

/** Why files failed, each reason once; with several reasons each names its files. said: what the form says already. */
export function whyFailed(files: readonly AttachedFile[], said = ""): string[] {
  const names = new Map<string, string[]>();
  for (const { state, why, name } of files) if (state === "failed" && why) names.set(why, [...(names.get(why) ?? []), name]);
  return [...names].map(([why, of]) => (names.size > 1 ? `${of.join(", ")}: ${why}` : why)).filter((line) => line !== said);
}

/** What a screen reader says once nothing goes up any more. Empty while something does, and without files. */
export function spokenFiles(files: readonly AttachedFile[]): string {
  if (!files.length || files.some((f) => f.state === "up")) return "";
  const bad = files.filter((f) => f.state !== "ready");
  if (!bad.length) return `${countFiles(files.length)} ready`;
  return `${bad.map((f) => f.name).join(", ")} not uploaded`;
}
