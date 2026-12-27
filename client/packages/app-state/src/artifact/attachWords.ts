// What the Attach row says, the same on the web and the phone.
import { fileSize } from "../format.ts";
import { countFiles, MAX_FILES, type AttachedFile } from "./keptFiles.ts";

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
  goingUp: (name: string) => `${name} going up`,
  removed: (name: string) => `${name} removed`,
  tooMany: (names: readonly string[]) =>
    `${names[0]}${names.length > 1 ? ` and ${names.length - 1} more weren't` : " wasn't"} added: ${MAX_FILES} files is the most.`,
  /** Once a video is attached: its own data isn't taken out. */
  videos: "Videos keep the place and time they were filmed.",
  needsWords: "Write a few words to go with the files.",
  lost: (names: readonly string[]) =>
    `Add ${names.join(", ")} again, or remove ${names.length === 1 ? "it" : "them"}: not all of it was up.`,
  /** They were up, but a day went by before they were sent, and their bytes are not on the device any more. */
  late: (names: readonly string[]) =>
    `${names.join(", ")} waited more than a day and ${names.length === 1 ? "isn't" : "aren't"} on the server any more. Change what ${names.length === 1 ? "it goes" : "they go"} with: add ${names.length === 1 ? "it" : "them"} again, or remove ${names.length === 1 ? "it" : "them"}.`,
  /** A server from before 0.3.8 would drop them. */
  notTogether: "This server can't take files with several answers at once. Send what has files on its own, or remove the files.",
  notTogetherReview: "This server can't take files with a decision that has others with it. Send the queue first, then send these files.",
};

/** The line under a file's name: "241 KB · ready", "8.0 MB · 62%". */
export function fileState(f: AttachedFile): string {
  const size = fileSize(f.size);
  switch (f.state) {
    case "ready":
      return `${size} · ready`;
    case "waits":
      return `${size} · waits`;
    case "up":
      return `${size} · ${Math.round(f.part * 100)}%`;
    case "gone":
    case "failed":
      return "Not sent up";
  }
}

/** Beside Attach: what Send waits for. Nothing when it waits for nothing. needsWords: the files can't go alone. */
export function attachNote(files: readonly AttachedFile[], needsWords: boolean): string | undefined {
  const up = files.filter((f) => f.state === "up").length;
  if (up) return `${countFiles(up)} still going up`;
  if (files.length && needsWords) return attachWords.needsWords;
  const away = files.filter((f) => f.state === "waits" && f.why).length;
  if (away) return `${countFiles(away)} ${away === 1 ? "waits" : "wait"} for a connection`;
  return files.length >= MAX_FILES ? `${MAX_FILES} files is the most.` : undefined;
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
  return `${bad.map((f) => f.name).join(", ")} not sent up`;
}
