/** An XMLHttpRequest whose answer names the address away: as on the phone, it goes there by itself. Notes both in asked. */
export function sendsOnTo(asked: string[], away: string) {
  return class {
    status = 200;
    readyState = 2;
    responseText = "<title>Elsewhere · Cadenza</title>";
    onload?: () => void;
    onreadystatechange?: () => void;
    open = (_: string, url: string) => void asked.push(url, away);
    setRequestHeader = () => undefined;
    getResponseHeader = () => "7";
    abort = () => undefined;
    send() {
      this.onreadystatechange?.();
      this.onload?.();
    }
  };
}
