// In place of React Native's own URL and URLSearchParams (metro/leaveOut.js). Expo puts its own there while it starts, so
// loading this file means that something asked for a URL before Expo did.
throw new Error("This app leaves out React Native's own URL: Expo's takes its place, and wasn't there yet.");
