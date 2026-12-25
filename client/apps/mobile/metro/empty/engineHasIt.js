// In place of React Native's own promises and generators (metro/leaveOut.js). It loads this file only on an engine that
// has none, so loading it is the mistake.
throw new Error("This app leaves out React Native's own promises and generators: it needs an engine that has them, like Hermes.");
