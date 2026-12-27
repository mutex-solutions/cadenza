// The question before words go that only the open page has: this device has no room for them, and the server isn't there.
export const leaving = {
  title: "Your changes aren't saved",
  browser: "This browser couldn't keep your changes, and the server doesn't have them. Copy them before leaving.",
  /** A form goes to no server until it is sent. */
  form: "This browser couldn't keep what you filled in. Copy it before leaving.",
  drawing: "This browser couldn't keep your drawing, and the server doesn't have it. Download it before leaving.",
  phone: "This phone couldn't keep your changes, and the server doesn't have them. Copy them before leaving.",
  /** A note of this phone only. */
  phoneOnly: "This phone couldn't keep your changes. Copy them before leaving.",
  copy: "Copy text",
  download: "Download",
  again: "Try again",
  still: "Still not saved.",
  leave: "Leave without them",
} as const;
