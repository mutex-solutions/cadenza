/**
 * Only the lazy screens about keys for agents load these words. Sentences made from a request, a time or a count are in
 * @cadenza/app-state/keys (plan, receipt, computers, times).
 */

export const agentKeys = {
  title: "Keys for agents",
  hint: "What agents use now, their requests, and computers that may ask",
  back: "Back",
  show: "Show",
  tabs: { use: "In use", requests: "Requests", computers: "Computers" },
  toAll: { use: "All in use", requests: "All requests", computers: "All computers" },
  libraryGroup: "Keys in use",
  emptyUse: "No key is in use.",
  emptyRequests: "No request yet.",
  gone: "This request isn’t there any more.",
  requestFrom: "Request from",
  tryAgain: "Try again",

  card: {
    label: { key: "Key", keys: "Details", signIn: "Sign-in", code: "Code" },
    says: "The agent says",
    unusual: "This address has unusual letters.",
    long: "Check the end of this address.",
    submits: "Cadenza also submits the form.",
    local: (computer: string) => `A page on ${computer} itself.`,
    once: "Once, for this command",
    thisCommand: "This command",
    planned: "Planned command",
    howLong: "How long",
    asked: "asked",
    times: { 0: "Once", 900: "15 min", 3600: "1 hour", 86400: "1 day" },
    andAny: "And any command",
    pageAgain: "This page again",
    until: (time: string) => `until ${time}`,
    important: "For something important, choose Once.",
    details: "Details",
    folder: "Folder",
    program: "Program",
    way: { key: "How it gets the key", keys: "How it gets the keys" },
    otherProgram: "The file has another name than the command:",
    added: "The agent also sets",
    key: "Key",
    refuse: "Refuse",
    fillIn: "Fill in",
    fillAndPress: "Fill in and submit",
    passkey: { what: "This site wants a passkey.", how: (computer: string) => `Sign in yourself in the agent’s browser on ${computer}.` },
    signedIn: "I signed in",
    before: (time: string) => `Answer before ${time}.`,
    give: "Give once",
    /** What to look for follows it: the site's host, or thisAddress where that doesn't fit on one line. */
    search: (code: boolean) => `In your password manager${code ? " or authenticator app" : ""}, search for `,
    thisAddress: "this address",
    copy: "Copy",
    copySite: "Copy the site’s address",
    copied: "Copied",
    clear: "Clear",
    secretField: "secret text field",
    unlock: "Unlock to enter keys",
    fields: {
      short: "Too short.",
      long: "Too long.",
      hidden: "It has a tab or another letter that can’t be typed.",
      lines: "Keys with several lines don’t work yet.",
      linesOther: "One line only.",
    },
    notes: {
      left: "You were away for a minute, so the fields were emptied.",
      notArrived: "It didn’t arrive. Enter it again.",
      notSaid: "It didn’t arrive. Press it again.",
      notSealed: "It couldn’t be locked for the computer, so nothing was sent. Try again.",
      changed: "Something about this request changed. Read it again.",
    },
    unsure: "Checking whether it arrived…",
    late: "The time for this request is over, or a clock is wrong.",
  },

  receipt: {
    stop: "Stop",
    running: "Running commands end too.",
    kept: {
      one: "A program may have kept it. To end the key itself, delete it where you made it.",
      many: "A program may have kept them. To prevent reuse, change the password or revoke the key.",
      page: (computer: string) => `The agent may still be signed in. To end that, sign out in its browser on ${computer}.`,
    },
    omitted: "Command not kept",
    more: (count: number) => `and ${count} more`,
  },

  veiled: {
    first: "Compare the eight words first.",
    changed: (computer: string) =>
      `${computer} isn’t the computer you compared here before. Nothing can be given to it now. If you didn’t pair it again, don’t enter keys on this server.`,
    compare: "Compare",
    removed: (computer: string) => `${computer} was removed after this. Only the time and result stay.`,
    update: "Update Cadenza to see this request.",
    broken: "This request doesn’t come from the computer, or can’t be read. Nothing can be sent for it.",
  },

  computers: {
    label: "Computer",
    gone: "This computer isn’t there any more.",
    none: "No computer yet. On the computer where your agent works, run:",
    terminal: "In a terminal",
    pair: "cadenza key pair",
    status: "cadenza key status",
    own: (computer: string) => `In your own terminal on ${computer}, run`,
    same: "Does it show the same eight words?",
    once: "Each phone and browser compares once.",
    different: "If one is different, someone else could read your keys.",
    differ: "They don’t match",
    match: "They match",
    matchAllow: "They match, allow",
    beforeDiffer: (computer: string) =>
      `If they don’t match, ${computer} can’t ask any more and gets no new uses. Running commands end too.`,
    compareOf: "Compare the words of",
    compareAgain: "Compare again",
    state: {
      new: { above: "New computer", below: "Let its agents ask you for keys?" },
      allowed: { above: "Allowed computer", below: "Its agents can ask you for keys." },
      blocked: { above: "Blocked computer", below: "Its agents can’t ask you for keys." },
      nomatch: { above: "Not allowed", below: "The words didn’t match. Its agents can’t ask you for keys." },
    },
    really: "If they really differ, remove it and don’t enter keys on this server.",
    block: "Block",
    remove: "Remove",
    allowAgain: "Allow again",
    both: "Both end its requests and stop new uses. Running commands end too.",
    keep: "Keep",
    sure: "Remove this computer?",
    sureText: "Its agents can ask again only after you pair it and compare its words.",
    unchecked: "Cadenza couldn’t check this computer. Remove it, then pair it again.",
    update: "Update Cadenza to use this computer.",
  },
} as const;

type Pick = 0 | 900 | 3600 | 86400;

/** What the button of a card says: what happens, and for how long where it may happen again. */
export function giveText(request: { method: string; submit: string }, pick: Pick, passkey: boolean, end: string): string {
  const { card } = agentKeys;
  if (passkey) return card.signedIn;
  if (request.method !== "fill") return pick ? `Give ${card.until(end)}` : card.give;
  const what = request.submit ? card.fillAndPress : card.fillIn;
  return pick ? `${what} ${card.until(end)}` : what;
}

/** What to know after a use. computer: the one whose browser may still be signed in. */
export function keptText(kept: keyof typeof agentKeys.receipt.kept, computer: string): string {
  const { page, ...rest } = agentKeys.receipt.kept;
  return kept === "page" ? page(computer) : rest[kept];
}
