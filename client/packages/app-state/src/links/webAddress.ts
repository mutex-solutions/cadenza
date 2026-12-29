/**
 * An address a server names, when it is a web page or file the apps may open or load; "" for anything else, such as a
 * call or another app.
 */
export function webAddress(address: unknown): string {
  return typeof address === "string" && address.length <= 4096 && /^https?:\/\/[^/?#\s]/i.test(address) ? address : "";
}
