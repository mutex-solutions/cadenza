const count = (n: number) => `Shared with ${n - 1}`;

/** An artifact with other people in it: yours, or somebody else's opened to you as itself. */
export const member = {
  crumb: "Shared with you",
  checkFailed: "Could not check sharing.",
  requestsFailed: "Could not check agent requests.",
  people: "Who can see it",
  all: "You see everything in it, also older versions. Everybody who has it sees your name.",
  owner: "Owner",
  agentSwitch: "Your agents can open this",
  agentHint: "Your access rules still apply. The owner sees when an agent opens it.",
  edit: "Can edit",
  view: "Can view",
  said: "Comments and answers",
  answered: "The answer",
  open: "Not answered yet",
  /** Who can read an opened artifact, while only agents can beside its owner. */
  readBy: "Readable by",
  /** The same once people are in it, who are counted beside it. */
  agents: "Agents:",
  /** The server count includes the owner; the label counts only others. */
  count,
  /** The two in one line, "Agents: Only you · Shared with 3". With nobody in, only who reads it: "Only you". */
  withPeople: (readers: string, n = 1) => (n > 1 ? `${readers === "Only you" ? `Agents: ${readers}` : readers} · ${count(n)}` : readers),
  /** Words in somebody else's note that it doesn't take any more: on its page, and as a row of the library. */
  notSaved: "Not saved",
  showWords: "Show my words",
  notSavedRow: (title: string) => `${title}, not saved`,
  notSavedWhy: (owner: string) => `Not saved · ${owner} no longer lets you edit it`,
  wordsToCopy: "Your words are still here to copy.",
  deleteWords: "Discard",
  wordsDeleted: "Your words were deleted",
  /** The web page is older than its server and can't show who wrote what. The phone says the server's words. */
  oldPage: "This page needs an update to open this artifact: others wrote in it, and the page can't show who.",
  reload: "Reload",
  blocking:
    "Everything they shared with you closes, and they can't share with you again. The server's admins get a report about their account, not the artifact. You can unblock them in Settings → People.",
} as const;
