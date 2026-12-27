// A name the owner writes after removal offers a fresh invitation, not access.
import { expect, test } from "./people.ts";

for (const first of ["removal", "an editor's request"]) {
  test(`an owner comment offers Invite after ${first}`, async ({ town, browser }) => {
    const { long, mai } = town;
    const { thread, post } = await (await long.agent()).post("Spring checkout", "Can we ship on Tuesday?");
    if (first === "removal") {
      await long.lets(mai, thread, "view");
      await long.client.call("share-person-set", { params: { id: thread, person: await mai.idOn(thread, long) }, body: { removed: true } });
    } else {
      const editor = await town.join("lan", "Lan");
      await long.lets(editor, thread, "edit");
      await editor.client.call("add-reply", { body: { post_id: post, kind: "note", text: "Ask @mai" } });
      await expect
        .poll(async () => (await long.client.call("mention-questions", { params: { id: thread } })).items[0]?.excerpt)
        .toBe("Ask @mai");
    }
    const owner = await long.opens(browser);
    await owner.read(thread);
    const { page } = owner;
    await page.keyboard.press("c");
    const box = owner.dialog("Comment");
    await box.getByRole("textbox").fill("Please check the dates, @mai.");
    await box.getByRole("button", { name: "Send", exact: true }).click();
    const card = page.getByRole("region", { name: "Your mention didn’t invite @mai" });
    await expect(card).toBeVisible();
    expect(await mai.standing(thread)).toBe("not_found");
    await page.setViewportSize({ width: 390, height: 844 });
    await card.getByRole("button", { name: "Invite", exact: true }).click();
    await expect(card).toHaveCount(0);
    await mai.client.call("shared-decide", { params: { id: thread }, body: { decision: "once" } });
    expect(await mai.standing(thread)).toBe("view");
  });
}
