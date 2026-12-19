/** The emailed 6-digit code both apps ask for after "email me a code". */

/** How many digits an emailed code has. */
export const CODE_LENGTH = 6;

/** The digits of what was typed or pasted ("123 456", "123-456"), at most CODE_LENGTH. */
export function codeDigits(text: string): string {
  return text.replace(/[^0-9]/g, "").slice(0, CODE_LENGTH);
}

/** The line above the code field; the address is the one the person typed. */
export function codeSentTo(email: string): string {
  return `Enter the code we sent to ${email.trim()}.`;
}

/** The resend button while it waits, then ready. */
export function resendLabel(secondsLeft: number): string {
  return secondsLeft > 0 ? `Resend in ${secondsLeft}s` : "Resend";
}
