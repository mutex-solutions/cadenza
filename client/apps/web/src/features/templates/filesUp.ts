// A form's files on their way up: its place is given back only once they are there.

export function filesUp(free: () => void) {
  let left = false;
  // Files on their way up, and what waits for the last of them.
  let files = 0;
  let waiting: (() => void)[] = [];
  return {
    busy(delta: number) {
      files += delta;
      if (files) return;
      for (const go of waiting) go();
      waiting = [];
      if (left) free();
    },
    /** The form is gone from the screen. Its place stays taken until its files are up. */
    leave() {
      left = true;
      if (!files) free();
    },
    /** It is open again. Resolves once the files of the time before are up; undefined when none is on its way. */
    back(): Promise<void> | undefined {
      left = false;
      return files ? new Promise((done) => waiting.push(done)) : undefined;
    },
  };
}
