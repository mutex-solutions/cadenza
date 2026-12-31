/** Release an unused fetch body without waiting for it or changing the result we got from the headers. */
export function discard({ body }: { body?: Response["body"] }): void {
  if (body && !body.locked) void body.cancel().catch(() => undefined);
}
