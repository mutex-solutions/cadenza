export const settings = {
  homePassword: "Password sign-in at home",
  homeConfirm: "Home sign-in",
  homeAlone: "Let other devices at home sign in with your password.",
  homeWithPasskey: "To sign in with your password, you also need a passkey.",
  homeUnavailable: "This does nothing right now: a password alone can't sign in on this server. Approve new devices with a code instead.",
  homeSaved: "Home network setting saved",
  homeWarning:
    "Keep this server off the internet, even through a tunnel or proxy. Without HTTPS, others on your network can read your password.",
  homeLocked: "Set by CADENZA_HOME_PASSWORD on the server.",
  homeBlocked: "The server and web addresses must use a private IP, localhost or a .local name.",
  mutedRequests: "Muted requests",
  unmute: "Unmute",
  thisPhone: "This phone",
  removeDeviceQuestion: (name: string) => `Remove ${name}?`,
  removeDeviceNote: "It will be signed out. To use it again, approve it again.",
  /** Under the devices, when this one can't sign out all of them. */
  signsOutOnlyOwn:
    "This device was approved with a code, so it can sign out only itself and the devices it approved. To sign out another one, use a device you signed in to yourself.",
  removesOnlyOwn:
    "This device was approved with a code, so it can remove only itself and the devices it approved. Remove the others on the server's own computer.",
  approveHow: 'On the new device, choose "Use a code from a signed-in device".',
  approveWarning: "Only approve a device you have in your hand. It gets the same access you have.",
  callsItself: (name: string) => `It calls itself “${name}”.`,
} as const;
