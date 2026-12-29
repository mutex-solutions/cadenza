import { expect, it } from "vitest";
import { isExported } from "./actions.ts";

it("takes an exported drawing by its shapes, not by a picture that is named like them", () => {
  const file = (name: string, type: string) => ({ file: { name, type, size: 1, sha256: name } });
  const picture = file("map.png", "image/png");
  expect(isExported([picture, file("map.excalidraw", "application/octet-stream"), picture])).toBe(true);
  expect(isExported([picture, file("map.excalidraw", "image/png")])).toBe(false);
});
