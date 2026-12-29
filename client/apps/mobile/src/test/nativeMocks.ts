// React Native's own mocks answer in every test. jest.spyOn on one of them gives that same mock, so mockRestore takes
// its answer away, and what the next test in the file renders fails on `undefined`.
import { beforeEach, jest } from "@jest/globals";
import { AccessibilityInfo, AppState, BackHandler, Keyboard, Linking } from "react-native";

jest.mock("../lib/modalTurns", () => jest.requireActual("./modalTurns"));
// Tests find a menu's row and a tab by what they are; what an iPhone calls them is in ui/readRole.test.tsx.
jest.mock("../ui/readRole", () => ({ readRole: (role: string) => role }));

const answers = [AccessibilityInfo, AppState, BackHandler, Keyboard, Linking].flatMap((module) =>
  Object.values(module)
    .filter((f) => jest.isMockFunction(f))
    .map((mock) => ({ mock, answer: mock.getMockImplementation() })),
);

beforeEach(() => {
  // One a test file gave another answer keeps that.
  for (const { mock, answer } of answers) if (answer && !mock.getMockImplementation()) mock.mockImplementation(answer);
});
