// An answer's text, read as it arrives. The app leaves out web streams (metro/leaveOut.js), but Expo's answers also tell
// of each piece by themselves.

/** What Expo's answers have besides a Response's (expo/src/winter/fetch/NativeRequest.ts). */
interface Pieces {
  /** Starts the telling; gives the whole body when all of it is here already. */
  startStreaming(): Promise<Uint8Array | null>;
  addListener(event: "didReceiveResponseData", heard: (piece: Uint8Array) => void): unknown;
  addListener(event: "didComplete", heard: () => void): unknown;
  addListener(event: "didFailWithError", heard: (error: string) => void): unknown;
}

const inPieces = (res: object): res is Pieces => "startStreaming" in res && "addListener" in res && typeof TextDecoder !== "undefined";

/**
 * Reads res as UTF-8. heard: after each piece. max: with so many bytes here the text so far is given; ending the request
 * is up to the caller. Any other answer than Expo's is read whole.
 */
export async function arrivingText(res: Response, { max = Infinity, heard }: { max?: number; heard?: () => void } = {}): Promise<string> {
  const from: object = res;
  if (!inPieces(from)) return res.text();
  const pieces: Uint8Array[] = [];
  let size = 0;
  await new Promise<void>((resolve, reject) => {
    const take = (piece: Uint8Array) => {
      if (size >= max) return;
      pieces.push(piece);
      size += piece.length;
      heard?.();
      if (size >= max) resolve();
    };
    from.addListener("didReceiveResponseData", take);
    from.addListener("didComplete", resolve);
    from.addListener("didFailWithError", (error) => reject(new Error(error)));
    from.startStreaming().then((whole) => {
      if (!whole) return;
      take(whole);
      resolve();
    }, reject);
  });
  const all = new Uint8Array(size);
  let at = 0;
  for (const piece of pieces) {
    all.set(piece, at);
    at += piece.length;
  }
  return new TextDecoder().decode(all);
}
