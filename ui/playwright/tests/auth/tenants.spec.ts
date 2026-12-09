import { expect, test } from "../../fixtures/test";

const tenants = [
  // Two tenants on one shared controller, told apart by the tenant header.
  { id: "team-a", name: "Team A", groups: ["platform"] },
  { id: "team-b", name: "Team B", groups: ["platform"] },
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

  test("withholds every tenant from a reader without a signed-in session", async ({ page }) => {
    // Mock mode has no proxy to require a sign-in from, so the tenant groups alone decide.
    await page.goto("/tenants/team-a/agents");
    await expect(page.getByRole("heading", { name: "Choose a tenant" })).toBeVisible();
    await expect(page.getByText("Your account has no assigned tenants.", { exact: false })).toBeVisible();
    await expect(page.getByTestId("agents-table")).toHaveCount(0);
  });
});

test.describe("auth required in mock mode", () => {
  test("opens the workspace even when the deployment requires SSO", async ({ page }) => {
    await page.route("**/env-config.js", (route) =>
      route.fulfill({
        contentType: "application/javascript",
        body: `window.environmentVariables = ${JSON.stringify({ SSO_REQUIRED: "true" })};`,
      }),
    );
    await page.goto("/agents");
    await expect(page.getByTestId("agents-table")).toBeVisible({ timeout: 30_000 });
    await expect(page.getByRole("button", { name: "Retry" })).toHaveCount(0);
  });
});
