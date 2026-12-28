/** Device changes still reach listeners, but affect neither library nor inbox. */
export function deviceChange(kind: string): boolean {
  return kind === "device.changed" || kind === "device.signed_in";
}
