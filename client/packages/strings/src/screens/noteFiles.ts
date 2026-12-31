const uploading = (n: number) => `Uploading ${n}…`;
const files = (n: number) => `${n} ${n === 1 ? "file" : "files"}`;

/** The files of a note on the phone, in one line while somebody types and there is little room. */
export const noteFiles = {
  uploading,
  /** What needs a look comes first: on a narrow screen with large text the end of the line is cut. */
  line: (n: number, under: number, failed: boolean) =>
    [failed && "Not added", under && uploading(under), files(n)].filter(Boolean).join(" · "),
  show: "Show",
  showLabel: (n: number) => `Show ${files(n)}. This hides the keyboard.`,
} as const;
