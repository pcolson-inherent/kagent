import { expect, test } from "../../fixtures/test";

/**
 * Configuration managed as code.
 *
 * A deployment with `allowConfigurationWrites: false`, or writer groups the reader is
 * not in, keeps configuration out of the UI's hands. The controller refuses every
 * write regardless; what this proves is that the UI stops offering them, and says
 * where the change is made when a bookmarked form is opened anyway.
 *
 * `?configuration=read-only` makes the mock controller answer `GetCurrentUser` the
 * way such a deployment does. The writable journey is checked first so a page that
 * never rendered the buttons at all cannot pass.
 */
test.describe("configuration managed as code", () => {
  test("hides every way to change configuration, but keeps it readable", async ({ page }) => {
    await page.goto("/models");
    await expect(page.getByTestId("models-table")).toBeVisible({ timeout: 30_000 });
    await expect(page.getByTestId("models-new")).toBeVisible();

    await page.goto("/models?configuration=read-only");
    const table = page.getByTestId("models-table");
    await expect(table).toBeVisible({ timeout: 30_000 });
    await expect(page.getByTestId("models-new")).toHaveCount(0);

    await table.locator('[data-testid^="row-actions-"]').first().click();
    await expect(page.locator('[data-testid^="row-edit-"]')).toHaveCount(0);
    await expect(page.locator('[data-testid^="row-copy-"]')).toHaveCount(0);
    await expect(page.locator('[data-testid^="row-delete-"]')).toHaveCount(0);
    await page.keyboard.press("Escape");

    await page.goto("/agents");
    await expect(page.getByTestId("agents-tabs")).toBeVisible({ timeout: 30_000 });
    await expect(page.getByTestId("agents-create")).toHaveCount(0);

    await page.goto("/models/new");
    await expect(page.getByTestId("configuration-read-only")).toBeVisible({ timeout: 30_000 });
    await expect(page.getByText("Configuration is managed as code")).toBeVisible();
  });
});
