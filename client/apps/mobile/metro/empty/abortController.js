// In place of the abort-controller library (metro/leaveOut.js), which expo-notifications loads for systems without one.
// React Native has one. This only looks whether it is there, without loading it.
if (!("AbortController" in globalThis && "AbortSignal" in globalThis))
  throw new Error("This app leaves out the abort-controller library: it needs React Native's own AbortController.");
