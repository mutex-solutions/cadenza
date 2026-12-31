import { UNTITLED_CANVAS } from "../untitledCanvas.ts";

export const noteEditor = {
  untitled: UNTITLED_CANVAS,
  label: "Note text",
  start: "Start writing",
  item: "Checklist item",
  done: (item: string) => `Done: ${item}`,
  notDone: (item: string) => `Not done: ${item}`,
  picture: "Picture",
  find: "Find",
  replace: "Replace",
  next: "Next",
  previous: "Previous",
  matchCase: "Match case",
  replaceAll: "Replace all",
  close: "Close",
} as const;

/** The web's field that takes what is typed until the editor stands. Another name: nobody should take it for the editor. */
export const earlyNote = "Note";
