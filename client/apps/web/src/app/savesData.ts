/** What browsers other than Safari and Firefox say of the connection. */
type Connection = { saveData?: boolean; effectiveType?: string };

/** Somebody who saves data or has the slowest connection gets no file before it is needed. */
export function savesData(): boolean {
  const { saveData, effectiveType = "" } = (navigator as { connection?: Connection }).connection ?? {};
  return !!saveData || effectiveType.endsWith("2g");
}
