export const sharing = {
  requests: "Share requests",
  requestsHint: "You can view it after you accept. You won't get notifications for requests.",
  request: "Share request",
  showTitle: "Show title",
  acceptOnce: "Accept once",
  acceptAlways: "Always accept",
  decline: "Decline",
  block: "Block and report",
  blockCopy:
    "You won't see their shares or receive new ones. Admins get the report and the copy. You can undo the block, but not the report.",
  mentionOff: "Ask me every time, even for people I know.",
  report: "Report",
  reportTitle: (title: string) => `Report “${title || "Untitled"}”?`,
  reportHint: "Tell this server's admins",
  reportHow:
    "Admins get your name, your reason and the artifact's title and text, not its files. An admin who sent it sees there's a report but not your name, unless they're the only admin. Reporting won't remove it or block the sender.",
  reportWhy: "Reason for admins (optional)",
  reported: "Report sent to admins",
  remove: "Remove from my library",
  removeTitle: (title: string) => `Remove “${title || "Untitled"}” from your library?`,
  removeHint: "The sender won't be told",
  removeGone: "No longer in your library",
} as const;
