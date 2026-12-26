// What the Attach row says, the same on the web and the phone.
import { fileSize } from "../format.ts";
import { countFiles, MAX_FILES, type AttachedFile } from "./keptFiles.ts";

export const attachWords = {
  attach: "Attach",
  list: "Attached files",
  /** Beside the button, where files can be pasted and dropped. */
  pasteOrDrop: "or paste, or drop files here",
  upTo: `up to ${MAX_FILES} files`,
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
  tooMany: (name: string) => `${name} wasn't added: ${MAX_FILES} files is the most.`,
  /** Once a video is attached: its own data isn't taken out. */
  videos: "Videos are sent as they are, with the place and time your camera saved in them.",
  goesAlong: "The agent gets the files to look at.",
  needsWords: "Write a few words to go with the files.",
  lost: (names: readonly string[]) =>
    `Add ${names.join(", ")} again, or remove ${names.length === 1 ? "it" : "them"}: not all of it was up.`,
  /** A server from before 0.3.8 would drop them. */
  notTogether: "This server can't take files with several answers at once. Send what has files on its own, or remove the files.",
  notTogetherReview: "This server can't take files with a decision that has other answers with it. Send those first.",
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
      return "Not sent up";
    case "failed":
      return f.why ? `Not sent up. ${f.why}` : "Not sent up";
  }
}

/** On the send button while files go up: "Send · 1 file still going up". */
export function sendWithFiles(label: string, files: readonly AttachedFile[]): string {
  const up = files.filter((f) => f.state === "up").length;
  return up ? `${label} · ${countFiles(up)} still going up` : label;
}

/** What a screen reader says once nothing goes up any more. Empty while something does, and without files. */
export function spokenFiles(files: readonly AttachedFile[]): string {
  if (!files.length || files.some((f) => f.state === "up")) return "";
  const bad = files.filter((f) => f.state !== "ready");
  if (!bad.length) return `${countFiles(files.length)} ready`;
  return `${bad.map((f) => f.name).join(", ")} not sent up`;
}
