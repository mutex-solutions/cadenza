export const settings = {
  mutedRequests: "Muted requests",
  mutedHint: "Muted: can't ask you for anything",
  unmute: "Unmute",
  thisPhone: "This phone",
  removeDeviceQuestion: (name: string) => `Remove ${name}?`,
  removeDeviceNote: "It is signed out and must be approved again.",
  approveWarning: "Only approve a device you have in your hand. It gets the same access you have.",
  callsItself: (name: string) => `It calls itself “${name}”.`,
} as const;
