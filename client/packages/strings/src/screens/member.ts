const count = (n: number) => `Shared with ${n - 1}`;
const invited = (n: number) => `${n} invited`;
/** Who can open it beside you, and who was asked: "Shared with 2 · 1 invited"; "" for nobody. */
const others = (n: number, asked: number) => [n > 1 && count(n), asked && invited(asked)].filter(Boolean).join(" · ");

/** An artifact with other people in it: yours, or somebody else's opened to you as itself. */
export const member = {
  crumb: "Shared with you",
  checkFailed: "Couldn't load sharing.",
  requestsFailed: "Couldn't check agent requests.",
  people: "Who can see it",
  all: "You can see all versions. Everyone with access sees your name.",
  owner: "Owner",
  agentSwitch: "Your agents can open this",
  agentHint: "Your access rules still apply. The owner sees when an agent opens it.",
  edit: "Can edit",
  view: "Can view",
  said: "Comments and answers",
  answered: "The answer",
  open: "Not answered yet",
  /**
   * The words before who can read an opened artifact: while only agents can beside its owner, and once people are in it,
   * who are counted beside it. "Agents see the title", "All my agents" and "Hidden from agents" say it by themselves.
   */
  readBy: (readers: string, people: boolean) =>
    /^(Agents see|All my agents|Hidden)/.test(readers) ? "" : people ? "Agents: " : "Readable by ",
  /** The server count includes the owner; the label counts only others. */
  count,
  invited,
  others,
  /** The two in one line, "Agents: Only you · Shared with 3". With nobody in, who reads it and who was asked: "Only you · 1 invited". */
  withPeople: (readers: string, n = 1, asked = 0) =>
    [n > 1 && readers === "Only you" ? `Agents: ${readers}` : readers, others(n, asked)].filter(Boolean).join(" · "),
  /** Words in somebody else's note that it doesn't take any more: on its page, and as a row of the library. */
  notSaved: "Not saved",
  showWords: "Show my text",
  notSavedRow: (title: string) => `${title}, not saved`,
  notSavedWhy: (owner: string) => `Not saved · ${owner} no longer lets you edit it`,
  wordsToCopy: "Your text is still here to copy.",
  deleteWords: "Discard",
  wordsDeleted: "Your text was deleted",
  /** The web page is older than its server and can't show who wrote what. The phone says the server's words. */
  oldPage: "Reload to open this artifact. This page is out of date and can't show who wrote what.",
  reload: "Reload",
  blocking:
    "You'll lose access to everything they shared. They can't share with you again. Admins get a report about their account, not the artifact. Unblock in Settings → People.",
} as const;
