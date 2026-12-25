import { expect, it } from "vitest";
import appJson from "../../app.json";
import icon from "../../assets/images/notification-icon.png?inline";

/** The pixels of a PNG with 8 bits, transparency and unfiltered rows, as red, green, blue and alpha. */
async function pixels(url: string) {
  const file = Uint8Array.from(atob(url.split(",")[1] ?? ""), (c) => c.charCodeAt(0));
  const view = new DataView(file.buffer);
  const [width, height] = [view.getUint32(16), view.getUint32(20)];
  const data = String.fromCharCode(...file).indexOf("IDAT") + 4;
  const packed = new Blob([file.slice(data, data + view.getUint32(data - 8))]).stream();
  const raw = new Uint8Array(await new Response(packed.pipeThrough(new DecompressionStream("deflate"))).arrayBuffer());
  const row = width * 4 + 1;
  expect(raw).toHaveLength(row * height);
  const at = (x: number, y: number) => [...raw.subarray(y * row + 1 + x * 4, y * row + 5 + x * 4)];
  return { width, height, at };
}

it("Android gets a white picture on nothing: it draws the shape only, and a filled one as a square", async () => {
  const [, options] = appJson.expo.plugins.find((p) => p[0] === "expo-notifications") as [string, { icon?: string }];
  expect(options.icon).toBe("./assets/images/notification-icon.png");
  const { width, height, at } = await pixels(icon);
  expect([width, height]).toEqual([96, 96]);
  const all = Array.from({ length: width * height }, (_, i) => at(i % width, Math.floor(i / width)));
  expect(all.every(([r, g, b]) => r === 255 && g === 255 && b === 255)).toBe(true);
  // The corner, the ring, the room inside it and the dot.
  expect([at(0, 0), at(48, 13), at(48, 26), at(48, 48)].map((p) => p[3])).toEqual([0, 255, 0, 255]);
});
