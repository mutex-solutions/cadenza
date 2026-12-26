import { expect, it } from "vitest";
import { podsAskedFor } from "./linked.mjs";
import { podsFromRepos } from "./pods.mjs";

it("reads the pods a podspec asks for, without those of its tests", () => {
  const spec = `
  s.dependency 'ExpoModulesCore'
  s.dependency "React-Core/Default", "~> 1"
  ss.dependency('SDWebImage', '~> 5.21')
  # s.dependency 'Left'
  s.test_spec 'Tests' do |test_spec|
    test_spec.dependency 'ExpoModulesTestCore'
  end`;
  expect(podsAskedFor(spec)).toEqual(["ExpoModulesCore", "React-Core", "SDWebImage"]);
});

it("reads the pods that come from a spec repository out of a Podfile.lock", () => {
  const lock = `PODS:
  - ReachabilitySwift (5.2.4)

SPEC REPOS:
  trunk:
    - ReachabilitySwift
    - "SDWebImage"

EXTERNAL SOURCES:
  Expo:
    :path: "../node_modules/expo"
`;
  expect(podsFromRepos(lock)).toEqual(["ReachabilitySwift", "SDWebImage"]);
  expect(podsFromRepos("PODS:\n  - A (1)\n")).toEqual([]);
});
