// Component tests (*.test.tsx) render screens with React Native Testing
// Library on jest-expo's mocked native modules. Plain logic stays on Vitest
// (*.test.ts), which runs without React Native.
module.exports = {
  preset: "jest-expo",
  setupFilesAfterEnv: ["<rootDir>/src/test/nativeMocks.ts"],
  testMatch: ["<rootDir>/src/**/*.test.tsx"],
  transformIgnorePatterns: [
    "node_modules/(?!(\\.pnpm|((jest-)?react-native|@react-native(-community)?)|expo(nent)?|@expo(nent)?/.*|@expo-google-fonts/.*|react-navigation|@react-navigation/.*|@cadenza/.*|@noble/.*|@hpke/.*|mlkem|react-native-.*))",
  ],
  // Rendering screens is heavy: one worker per core starves each test past
  // the 5 s default when the whole workspace runs at once (CI, pnpm -r test).
  maxWorkers: "50%",
  testTimeout: 20000,
};
