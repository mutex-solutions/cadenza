/** Whether this page is open on the server's own computer (a loopback address), where a Local server's setup needs no token and its password works. */
export function onServerComputer(hostname: string = location.hostname): boolean {
  return ["localhost", "127.0.0.1", "[::1]", "::1"].includes(hostname);
}
