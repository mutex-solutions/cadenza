import { PlainError } from "@cadenza/app-transport";
import { useCallback, useMemo, useState, useSyncExternalStore, type ClipboardEvent, type DragEvent } from "react";
import { Attaching, type AttachedFile, type AttachPlace, type PickedFile } from "@cadenza/app-state";
import type { FileRef } from "@cadenza/app-transport/api";
import { useServices, type Services } from "../../../app/services.tsx";
import { useWhenBack } from "../useWhenBack.ts";
import { subscribeAnswers, useAnswers } from "../cards/answers.ts";

/** What goes up in this tab, by server. It goes on while a dialog is closed or another screen is open. */
const running = new WeakMap<object, Attaching<File>>();

export function attachingOf({ client, upload }: Services): Attaching<File> {
  const known = running.get(client);
  if (known) return known;
  const all = new Attaching<File>({
    async send(file, _, how) {
      const [ref] = await upload([file], how);
      if (!ref) throw new PlainError(`${file.name} didn't upload.`);
      return ref;
    },
  });
  // A reload loses the bytes of what isn't up yet, also when its form was closed: the browser asks first.
  const ask = (e: BeforeUnloadEvent) => {
    if (!all.losable()) return;
    e.preventDefault();
    e.returnValue = "";
  };
  all.subscribe(() => (all.losable() ? window.addEventListener("beforeunload", ask) : window.removeEventListener("beforeunload", ask)));
  running.set(client, all);
  return all;
}

/** The type a file is checked by: a video the server doesn't play is stored as any other file, with that limit. */
function checkedType({ name, type }: File): string {
  if (type.startsWith("image/") || type === "video/mp4") return type;
  return /\.html?$/i.test(name) ? "text/html" : "application/octet-stream";
}

const picked = (file: File): PickedFile<File> => ({ name: file.name || "file", size: file.size, type: checkedType(file), source: file });

export interface Attached {
  files: AttachedFile[];
  /** Why the last ones picked were not added. */
  refused: string[];
  /** The first takes the place of the lost one with the id instead. */
  add: (files: File[], instead?: string) => void;
  retry: (id: string) => void;
  remove: (id: string) => void;
  sourceOf: (id: string) => File | undefined;
  /** Waits until all of them are up and returns them; fails when one can't go. */
  settle: () => Promise<FileRef[]>;
  /** The words wait in the queue, and their files with them: they may have to come up again before they are sent. */
  queued: () => void;
  /** The words with these files went. */
  sent: () => void;
  /** Paste and drop, for the form around the row. off: the words are on their way, nothing can be added. */
  takes: (off: boolean) => ReturnType<typeof takesFiles>;
}

const hasFiles = (e: DragEvent) => e.dataTransfer.types.includes("Files");

/** What a form needs to take files that are pasted or dropped on it. */
function takesFiles(add: (files: File[]) => void, off: boolean, [over, setOver]: [boolean, (over: boolean) => void]) {
  return {
    "data-takes-files": "",
    "data-over": over ? "" : undefined,
    onPaste: (e: ClipboardEvent) => {
      const pasted = [...e.clipboardData.files];
      if (!pasted.length) return;
      e.preventDefault();
      if (!off) add(pasted);
    },
    onDragOver: (e: DragEvent) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      setOver(!off);
    },
    onDragLeave: (e: DragEvent) => {
      if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setOver(false);
    },
    onDrop: (e: DragEvent) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      setOver(false);
      if (!off) add([...e.dataTransfer.files]);
    },
  };
}

/** The files attached to the words kept under a key. onRemove: what went wrong with a file goes with it. */
export function useAttached(key: string, onRemove?: () => void): Attached {
  const services = useServices();
  const answers = useAnswers();
  const all = attachingOf(services);
  const subscribe = useCallback(
    (f: () => void) => {
      const stops = [all.subscribe(f), subscribeAnswers(f)];
      return () => stops.forEach((stop) => stop());
    },
    [all],
  );
  useSyncExternalStore(subscribe, () => `${all.version} ${answers.read(key).files ?? ""}`);
  const place = useMemo<AttachPlace>(
    () => ({
      read: () => answers.read(key).files,
      keep: (files, changed) => answers.keep(key, { ...answers.read(key), files, ...(changed ? { failed: undefined } : {}) }),
    }),
    [answers, key],
  );
  const [refused, setRefused] = useState<string[]>([]);
  const over = useState(false);
  const files = all.list(place);
  useWhenBack(all.back);

  const add = (more: File[], instead?: string) => {
    if (more.length) setRefused(all.add(place, more.map(picked), instead));
  };
  return {
    files,
    refused,
    add,
    retry: (id) => all.retry(place, id),
    remove: (id) => {
      setRefused([]);
      all.remove(place, id);
      onRemove?.();
    },
    sourceOf: (id) => all.sourceOf(id),
    settle: () => all.settle(place),
    queued: () => setRefused([]),
    sent: () => {
      setRefused([]);
      all.sent(place, files);
    },
    takes: (off) => takesFiles(add, off, over),
  };
}
