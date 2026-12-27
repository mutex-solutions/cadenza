export const sources = {
  title: "Sources",
  add: "Add a source",
  remove: "Remove",
  keepIt: "Keep it",
  removeQuestion: (name: string) => `Remove ${name} from this phone?`,
  signOutQuestion: (name: string) => `Sign out of ${name}?`,
  signOutNote: (name: string) => `${name} stays in your sources. Sign in again to see it.`,
  removeNote: (name: string, host?: string) =>
    host && host !== name ? `${name} is ${host}. Nothing on it changes.` : `Nothing on ${name} changes.`,
  removed: "Removed from this phone",
  removedElsewhere: "Removed on another device. It stays on this phone until what you wrote here is sent.",
  goneHere: (name: string) => `${name} was removed on another device, so it closed here too.`,
  signOutGoes: (name: string) => `${name} will also be removed from this phone, because you removed it on another device.`,
  unreadHere: "This phone couldn't read everything you wrote, so some of it may not have been sent.",
  keptHere: (name: string) => `${name} was removed on another device. It stays here until what you wrote is sent.`,
  stay: "Stay",
  deleteAndRemove: "Delete and remove",
} as const;
