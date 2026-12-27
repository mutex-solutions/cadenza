import { expect, it, jest } from "@jest/globals";
import { act, render } from "@testing-library/react-native";
import { heardFeatures } from "@cadenza/app-state";
import { ownerSteps, playSteps } from "@cadenza/key-card/test/stories";
import { fakeKeyPhone } from "../../test/keyPhone";
import { shellOf } from "../../test/shellSources";
import { InSource } from "../../test/source";
import { KeySettings } from "./KeySettings";
import type { RequestSlot } from "./slots";

const mockCards: RequestSlot[] = [];
jest.mock("./KeyCard", () => ({ KeyCard: (slot: RequestSlot) => (mockCards.push(slot), null) }));

it("hands a card a phone that can't unlock or hide its screen, until a build has the parts for it", async () => {
  const steps = ownerSteps("a warning that grows before the key is sent").filter((s) => s.route === "key-request");
  const { client, left } = playSteps(steps);
  heardFeatures(client as never, ["agent-keys"]);
  const { Wrapper } = shellOf([]);
  await render(
    <Wrapper>
      <InSource client={client as never} serverUrl={client.baseUrl}>
        <KeySettings request={steps[0]?.get?.id as string} onBack={() => undefined} />
      </InSource>
    </Wrapper>,
  );
  await act(async () => undefined);
  expect(left()).toEqual([]);
  const card = mockCards.at(-1);
  expect([card?.row.state, card?.row.warned]).toEqual(["waiting", "unknown"]);
  expect(await card?.phone.unlock("Send a key")).toBe("unavailable");
  expect(await card?.phone.hideScreen()).toBeUndefined();
});

it("the stand-in hides the screen until the last one lets go, each once", async () => {
  const { phone, asked, isHidden } = fakeKeyPhone();
  expect(await phone.unlock("Send a key")).toBe("unlocked");
  expect(asked).toEqual(["Send a key"]);
  const [one, two] = [await phone.hideScreen(), await phone.hideScreen()];
  one?.();
  one?.();
  expect(isHidden()).toBe(true);
  two?.();
  expect(isHidden()).toBe(false);
  const without = fakeKeyPhone({ unlock: "cancelled", hides: false });
  expect([await without.phone.unlock(""), await without.phone.hideScreen(), without.isHidden()]).toEqual(["cancelled", undefined, false]);
});
