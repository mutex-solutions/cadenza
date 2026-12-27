// Drawing notices that include a file name, local time or another writer.
export function embeddedPage(file: string): string {
  return `${file} has a web page embedded in it. Remove it in Excalidraw first.`;
}

/** what: the web page, picture or link that can't be saved. The shape is selected on the board. */
export function unsaveableShape(what: string): string {
  return `${what} can't be saved in a drawing. It's selected: delete it, then save again.`;
}

/** Also said of a page whose part somebody writes. */
export function drawingConflict(version: number, writer?: string, doing: "drawing" | "writing" = "drawing"): string {
  const saved = writer ? `${writer} saved version ${version}` : `Version ${version} was saved`;
  return `${saved} while you were ${doing}. Yours isn't saved yet.`;
}

export function drawingTime(time: string): string {
  return `${time} on this device.`;
}

/** Which limit a drawing is over, with both numbers. */
export function drawingLimit(what: "shapes" | "pictures" | "bytes", n: number, limit: number): string {
  // Rounded up, so that a file just over 2 MB doesn't read "2.0 MB".
  if (what === "bytes") return `This drawing is ${(Math.ceil((n / limit) * 20) / 10).toFixed(1)} MB. It can have up to 2 MB.`;
  return `This drawing has ${n.toLocaleString("en")} ${what}. It can have up to ${limit.toLocaleString("en")}.`;
}
