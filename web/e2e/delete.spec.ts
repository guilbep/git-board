// Delete, from the issue's menu (GB-63): asked first, in a dialog that
// names each forge copy and says that it closes there; the issue then
// leaves the board.
import { expect, test } from "@playwright/test";
import { errors, identity, issue } from "./board";

test("Delete asks first, names each forge copy, and removes the issue", async ({
  page,
  request,
}) => {
  const errs = errors(page);
  await identity(request);
  const title = `E2E delete ${Date.now()}`;
  const made = await issue(request, title);
  // the e2e board has no forge: the thread comes back with one copy on it
  await page.route(
    (u) => u.pathname === `/api/issues/${made.id}`,
    async (route) => {
      if (route.request().method() !== "GET") return route.fallback();
      const r = await route.fetch();
      if (r.status() !== 200) return route.fulfill({ response: r });
      const body = {
        ...(await r.json()),
        forges: [
          {
            name: "GitHub",
            url: "https://example.com/o/r/issues/7",
            number: "7",
          },
        ],
      };
      await route.fulfill({ response: r, json: body });
    },
  );
  await page.goto(`/#/issues/${made.id}`);
  await expect(page.locator(".gb-head-title")).toHaveText(title);
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("menuitem", { name: /Delete this issue/ }).click();
  const dialog = page.getByRole("dialog", { name: "Delete this issue?" });
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText("GitHub #7: closes there");
  await expect(dialog).toContainText(
    "Deleted in git-board. This issue no longer syncs.",
  );
  // Cancel leaves it as it is
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await expect(dialog).toBeHidden();
  expect((await request.get(`/api/issues/${made.id}`)).ok()).toBeTruthy();
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("menuitem", { name: /Delete this issue/ }).click();
  await dialog.getByRole("button", { name: "Delete", exact: true }).click();
  await expect(page).toHaveURL(/#\/$/);
  const r = await request.get(
    `/api/issues?${new URLSearchParams({ filter: `"${title}"`, limit: "0" })}`,
  );
  expect(
    ((await r.json()) as { items: { title: string }[] }).items.filter(
      (i) => i.title === title,
    ),
  ).toEqual([]);
  expect(errs).toEqual([]);
});
