/** The server a key goes to, as a card and a receipt show it. Undefined for anything but a plain HTTPS address. */
export const hostOf = (address: string): string | undefined =>
  /^https:\/\/([a-z0-9](?:[a-z0-9.-]*[a-z0-9])?(?::\d{1,5})?)$/.exec(address)?.[1]?.replace(/:443$/, "");
