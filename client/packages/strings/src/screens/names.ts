/** The @name everybody gets: the screen after sign-up, the line before a first share, and Settings → People. */
export const names = {
  title: "Your @name",
  label: "@name",
  intro: "People here share with you by this name. They see it when you share with them.",
  introOwner: "You are the owner of this server. People you invite share with you by this name.",
  go: "Continue",
  notNow: "Not now",
  again: "Try again",
  goOn: "Continue",
  change: "Change",
  couldntSave: "Couldn't save.",
  kept: (name: string) => `@${name} is reserved for you. No one sees it until you share or accept something.`,
  on: (name: string, server: string) => `@${name} on ${server}`,
  taken: (was: string, name: string) =>
    `An admin removed @${was}. @${name} is reserved for you instead. No one sees it until you share or accept something.`,
  keptUntil: (day: string) => `Reserved for you until ${day}.`,
  changeAt: (day: string) => `You can change your @name again on ${day}.`,
  takeBack: "Take it back",
  recipient: "Email or @name",
  recipientPlace: "@name or email",
  tell: "Tell people: email or @name",
  /** Under the empty field, when the server knew nothing to make a name from. */
  choose: (server?: string) =>
    `Choose the @name people ${server ? `on ${server}` : "here"} see when you share. For example your first name.`,
  seen: {
    send: "They will see you as",
    accept: "The others there will see you as",
    agent: "It goes out as",
  },
  dialog: {
    title: "Change your @name",
    label: "New @name",
    old: (name: string) => `@${name} stays yours for 90 days. You can change again in 30 days.`,
    save: "Change name",
    firstTitle: "Choose your @name",
    first: "People here can share with you by this name right away. They see it when you share with them.",
    firstSave: "Save name",
  },
  known: "For anyone else, type their full @name or email.",
  noName: "No @name. That server is older, or they have not chosen one.",
} as const;
