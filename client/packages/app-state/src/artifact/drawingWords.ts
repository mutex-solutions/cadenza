// Drawing notices that include a file name, local time or another writer.
export function embeddedPage(file: string): string {
  return `${file} has a web page embedded in it. Remove it in Excalidraw first.`;
}

export function drawingConflict(version: number, writer?: string): string {
  const saved = writer ? `${writer} saved version ${version}` : `Version ${version} was saved`;
  return `${saved} while you were drawing. Yours isn't saved yet.`;
}

export function drawingTime(time: string): string {
  return `${time} on this device.`;
}
