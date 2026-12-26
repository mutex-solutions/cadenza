export const people = {
  copyTakenBack: "This copy was taken back.",
  share: "To send an artifact to someone, open it and choose Share → Send a copy.",
  handleHint: (handle: string) => `Your name here. People send to you as @${handle || "handle"}.`,
  handleIsEmail: "This is your own name here, not someone to add.",
} as const;
