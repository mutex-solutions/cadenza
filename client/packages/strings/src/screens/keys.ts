export const keys = {
  title: "Keys",
  singleOn: "Single-key shortcuts can be turned off in Settings → Keyboard. The Undo on each message works too.",
  singleOff:
    "Single-key shortcuts are off: these keys still work, and Commands (ctrl ;) runs the rest. Turn them on in Settings → Keyboard.",
  commands: "Commands",
  commandFind: "Type a command",
  commandNone: "No command matches.",
  commandNothing: "That command doesn't work on this screen.",
  adminOnly: "Admin is for owners and admins.",
  version: (n: number, of: number) => `Version ${n} of ${of}`,
  oneVersion: "There is only one version",
} as const;
