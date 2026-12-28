/** Some browsers clear isComposing before the key that confirms the word. */
export function composing(e: KeyboardEvent): boolean {
  return e.isComposing || e.keyCode === 229;
}
