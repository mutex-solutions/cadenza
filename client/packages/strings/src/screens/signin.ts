export const signin = {
  title: "Sign in",
  submit: "Sign in",
  /** The server signed the person in, but the browser dropped its cookie: the page and the server have two addresses. */
  noCookie: "Signed in, but the browser keeps no cookie for these two addresses: the app and the server need one name.",
} as const;
