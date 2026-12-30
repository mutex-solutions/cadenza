/**
 * What the picture viewer says. On its own, not in S: the viewer is also built as files of its own (the phone, public
 * pages), which would otherwise carry every sentence of the apps.
 */
export const PICTURES = {
  /** The button that hands a file to other apps. Only here: every place that names it reads this. */
  share: (video: boolean) => `Share ${video ? "video" : "picture"}`,
  download: (video: boolean) => `Download ${video ? "video" : "picture"}`,
  /** The menu of what has no button of its own. */
  more: "More",
  copyPicture: "Copy picture",
  background: "Background",
  comment: "Comment",
  commentAt: (time: string) => `Comment at ${time}`,
  close: "Close",
  next: "Next",
  previous: "Previous",
  larger: "Larger",
  smaller: "Smaller",
  fit: "Fit",
  wholePicture: "Whole picture",
  keyboardComment: "With the keyboard, your comment is about the whole picture. Use a pointer to choose a spot.",
  tapSpot: "Point at the spot",
  cancel: "Cancel",
  picture: "Picture",
  video: "Video",
  open: (name: string) => `Open picture: ${name}`,
  /** A drawing's words, then what its arrows join, e.g. "Checkout to Payment; Payment to Bank". */
  joined: (name: string, joins: string) => `${name}. Joined: ${joins}`,
  play: (name: string) => `Play video: ${name}`,
  /** Which one of several, e.g. "2 of 5". */
  nth: (n: number, of: number) => `${n} of ${of}`,
  loading: "Loading…",
  gone: "This picture can't be loaded",
  goneVideo: "This video can't be loaded",
  goneWhy: "Check your connection and try again.",
  othersOpen: "You can still open the others.",
  tryAgain: "Try again",
  onlySmall: "Only a small copy of this picture could be loaded.",
  getting: "Getting the file…",
  saved: "Saved",
  copied: "Picture copied",
  pressAgain: "The file is ready. Press Share once more.",
  notTaken: "That didn't work. Check your connection and try again.",
  notCopied: "Your browser didn't let Cadenza copy it. Download it instead.",
};
