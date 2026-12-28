/**
 * Words for letting an agent's program use a key. The feature is unfinished and off, so they are not among the shared
 * words: only its own screens load this file. No sentence may say that a key is safe.
 */
export const agentKeys = {
  title: "Keys for agents",
  hint: "Computers that may ask for a key",
  back: "Settings",
  show: "Show",
  computers: "Computers",
  history: "History",
  toHistory: "All requests",
  states: { pending: "Not compared yet", approved: "Allowed", blocked: "Blocked" },
  compare: "Compare words",
  allow: (computer: string) => `Allow requests from ${computer}`,
  allowAgain: (computer: string) => `Allow requests from ${computer} again`,
  block: (computer: string) => `Block requests from ${computer}`,
  remove: (computer: string) => `Remove ${computer}`,
  helper: "Helper",
  computer: "Computer",
  key: "Key",
  send: "Send",
  refuse: "Refuse",
  stop: "Stop",
  agentSays: "The agent says",
  /** On every request. until: a time of day. */
  use: (computer: string, address: string, until: string) =>
    `Programs and agents on ${computer} can use this key at ${address} until ${until} and see the replies. A reply could contain the key. Use a read-only key.`,
  /** Above a browser's field. */
  webOnly: (computer: string) =>
    `Don't type it on ${computer}: agents there may read it. Whoever runs this server could read what you type.`,
  admin: {
    title: (computer: string) => `An agent on ${computer} can take this key.`,
    text: "Agents there run as an administrator, so the helper cannot keep the key from them. Send only a key you would give the agent itself.",
  },
  unknown: {
    title: (computer: string) => `Cadenza could not check ${computer}.`,
    text: "An agent there may be able to take this key. Send only a key you would give the agent itself.",
  },
  sentAdmin: (computer: string) => `Sent to ${computer}, where agents run as an administrator. An agent there could take the key.`,
  sentUnknown: (computer: string) => `Sent to ${computer}. Cadenza could not check it; an agent there may be able to take the key.`,
  used: (times: number) => (times === 1 ? "Used once" : `Used ${times} times`),
  lastReply: (status: number) => `last reply ${status}`,
  notReported: "last use not reported",
} as const;
