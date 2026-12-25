// A note is one text: its title is the first line, the rest is its body. The two halves always come back as
// they went in, so a page can keep storing a title and a body.

/** The editor's text for a title and a body. */
export function joinNote(title: string, body: string): string {
  return `${title}\n${body}`;
}

/** The title and body of the editor's text: everything up to the first line end, and everything after it. */
export function splitNote(text: string): { title: string; body: string } {
  const at = text.indexOf("\n");
  return at < 0 ? { title: text, body: "" } : { title: text.slice(0, at), body: text.slice(at + 1) };
}
