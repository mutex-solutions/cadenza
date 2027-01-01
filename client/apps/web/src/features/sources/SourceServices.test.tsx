import { render } from "@testing-library/react";
import { createClient } from "@cadenza/app-transport";
import { fakeFetch } from "@cadenza/app-transport/test/fakes";
import { afterEach, expect, it } from "vitest";
import { makeServices } from "../../app/test/helpers.tsx";
import { ServicesProvider, useServices, type Services } from "../../app/services.tsx";
import { SourceServices } from "./SourceServices.tsx";
import { followSources } from "./pictures.ts";
import type { SourceScope } from "./sourceModel.ts";

const AT = "https://work.example";
const NAME = `cadenza_sources_${location.port}`;
afterEach(() => void (document.cookie = `${NAME}=; path=/; max-age=0`));

it("takes a source's files only from where it says they are", async () => {
  let url = "https://files.example/x";
  const f = fakeFetch({
    "GET /api/v1/files/ab": () => ({ body: { url, expires: 0, expires_in: 600 } }),
    "GET /api/v1/version": () => ({ body: { features: [], links_at: { files: ["https://files.example"], pages: [AT] } } }),
  });
  const client = createClient({ baseUrl: AT, fetch: (u, init) => f.fetch(String(u).replace(AT, ""), init) });
  const source = { id: "work.example", name: "Work", url: AT, addedAt: 1 };
  const library = { getState: () => ({ items: [] }) };
  const scope = { source, client, library, sync: {} } as unknown as SourceScope;
  followSources({ getState: () => ({ enabled: true, homeMode: "public", sources: [{ source }] }) as never, scope: () => scope });
  let inside: Services | undefined;
  const Inside = () => ((inside = useServices()), null);
  render(
    <ServicesProvider value={makeServices({}).services}>
      <SourceServices scope={scope}>
        <Inside />
      </SourceServices>
    </ServicesProvider>,
  );
  expect(await inside?.resolveFile("ab")).toBe(url);
  expect(document.cookie).toContain("https://files.example");
  // A new link goes the same way, past the one that is remembered.
  url = "https://files.example/new";
  expect(await inside?.resolveFile("ab")).toBe("https://files.example/x");
  expect(await inside?.newLink?.("ab")).toBe(url);
  url = "https://other.example/x";
  await expect(inside?.newLink?.("ab")).rejects.toThrow("Couldn't get the file");
  await expect(inside?.resolveFile("ab", "other name")).rejects.toThrow("Couldn't get the file");
  expect(document.cookie).not.toContain("other.example");
});
