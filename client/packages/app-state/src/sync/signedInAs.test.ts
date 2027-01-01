import { expect, it } from "vitest";
import type { Client } from "@cadenza/app-transport";
import { signedInAs } from "./signedInAs.ts";

const at = (me: object | null, people?: object) => {
  const call = async (name: string) => {
    const answer = name === "me" ? me : name === "people" ? people : undefined;
    if (!answer) throw new Error("away");
    return answer;
  };
  return { call } as unknown as Client;
};
const bee = { name: "", email: "bee@acme.dev", role: "member" };

it.each([
  ["the name others see", bee, { name: "Bee", handle: "bee" }, "Bee"],
  ["the @name without a name", bee, { name: "", handle: "bee" }, "@bee"],
  ["the email without either", bee, { name: "", handle: "" }, "bee@acme.dev"],
  ["the account's name on a server from before @names", { ...bee, name: "Bee" }, undefined, "Bee"],
  ["Owner of a server for one person", { name: "", email: "", role: "owner" }, { name: "", handle: "" }, "Owner"],
  ["nobody when the server doesn't say who", { owner_id: "o_1" }, undefined, ""],
  ["nobody when the server is away", null, undefined, ""],
])("says %s", async (_, me, people, name) => {
  expect(await signedInAs(at(me, people))).toBe(name);
});
