// In place of Expo's web streams (metro/leaveOut.js). Expo's fetch makes a stream for the body of every answer and locks
// it; the phone's own code reads the body. So this one can be made and locked, and everything else says what is missing.
(function () {
  const missing = (what) =>
    new Error(
      `This app leaves out Expo's web streams, so ${what} doesn't work. Read an answer with text(), json(), blob() or arrayBuffer(), or remove the rule in metro/leaveOut.js.`,
    );
  const refuse = (what) => () => {
    throw missing(what);
  };
  const reject = (what) => () => Promise.reject(missing(what));

  class ReadableStream {
    constructor(source) {
      if (source?.type !== undefined) throw missing("a stream of bytes");
      this._locked = false;
      // desiredSize as in the real one: 0 while open (Expo asks for nothing ahead) and after closing, null after an error.
      const controller = {
        desiredSize: 0,
        enqueue: refuse("putting data into a stream"),
        close() {},
        error() {
          controller.desiredSize = null;
        },
      };
      source?.start?.(controller);
    }
    get locked() {
      return this._locked;
    }
    getReader() {
      if (this._locked) throw new TypeError("This stream is already locked.");
      this._locked = true;
      return {
        // Made only when asked for: Expo never looks, and a refused promise nobody waits for would be an error of its own.
        get closed() {
          throw missing("waiting for the end of a stream");
        },
        read: reject("reading a stream"),
        cancel: reject("cancelling a stream"),
        releaseLock: refuse("unlocking a stream"),
      };
    }
  }
  Object.assign(ReadableStream.prototype, {
    cancel: reject("cancelling a stream"),
    tee: refuse("copying an answer"),
    pipeTo: reject("a pipe between streams"),
    pipeThrough: refuse("a pipe between streams"),
    values: refuse("reading a stream"),
    [Symbol.asyncIterator]: refuse("reading a stream"),
  });
  ReadableStream.from = refuse("making a stream");

  class WritableStream {
    constructor() {
      throw missing("writing to a stream");
    }
  }
  class TransformStream {
    constructor() {
      throw missing("changing a stream");
    }
  }

  for (const [name, value] of Object.entries({ ReadableStream, WritableStream, TransformStream })) {
    Object.defineProperty(globalThis, name, { value, writable: true, configurable: true });
  }
})();
