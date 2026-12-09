import { expect, test } from "../../fixtures/test";

const tenants = [
  { id: "team-a", name: "Team A", groups: ["platform"], apiBasePath: "/backends/team-a/api" },
  { id: "team-b", name: "Team B", groups: ["platform"], apiBasePath: "/backends/team-b/api" },
  { id: "finance", name: "Finance", groups: ["finance"], apiBasePath: "/backends/finance/api" },
];

test.describe("auth tenants", () => {
  test.beforeEach(async ({ page }) => {
    await page.route("**/env-config.js", (route) =>
      route.fulfill({
        contentType: "application/javascript",
        body: `window.environmentVariables = ${JSON.stringify({ TENANTS: JSON.stringify(tenants) })};`,
      }),
    );
  });

  test("shows the tenants assigned to the signed-in user and supports switching", async ({ page }) => {
    await page.goto("/?auth=authenticated");
    await expect(page.getByRole("heading", { name: "Choose a tenant" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Finance" })).toHaveCount(0);

    await page.getByRole("link", { name: "Team A" }).click();
    await expect(page).toHaveURL(/\/tenants\/team-a\/$/);
    await expect(page.getByTestId("header-user")).toContainText("alice");

    await page.getByRole("combobox", { name: "Tenant" }).click();
    await page.getByRole("option", { name: "Team B" }).click();
    await expect(page).toHaveURL(/\/tenants\/team-b\/$/);
    await expect(page.getByTestId("app-logo")).toHaveAttribute("href", "/tenants/team-b");
    await expect(page.getByRole("link", { name: "Sign out" })).toHaveAttribute(
      "href", "/oauth2/sign_out?rd=%2Flogin",
    );
  });

  test("opens an authorized deep link and preserves its tenant on reload", async ({ page }) => {
    await page.goto("/tenants/team-a/agents?auth=authenticated");
    await expect(page.getByTestId("agents-table")).toBeVisible();
    await page.reload();
    await expect(page.getByTestId("agents-table")).toBeVisible();
    await expect(page).toHaveURL(/\/tenants\/team-a\/agents/);
  });

  test("shows the picker for a direct link to a tenant outside the user's groups", async ({ page }) => {
    await page.goto("/tenants/finance/agents?auth=authenticated");
    await expect(page.getByRole("alert")).toHaveText("You do not have access to the requested tenant.");
    await expect(page.getByRole("link", { name: "Team A" })).toBeVisible();
    await expect(page.getByTestId("agents-table")).toHaveCount(0);
  });

  test("withholds the workspace until the proxy verifies a session", async ({ page }) => {
    await page.goto("/tenants/team-a/agents");
    await expect(page.getByRole("button", { name: "Retry" })).toBeVisible();
    await expect(page.getByText("Unable to verify your sign-in session.", { exact: false })).toBeVisible();
    await expect(page.getByTestId("agents-table")).toHaveCount(0);
  });
});
