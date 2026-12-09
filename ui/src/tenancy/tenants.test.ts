import { afterEach, describe, expect, it, vi } from "vitest";
import { configuredTenants, tenantAtPath, tenantsForGroups } from "./tenants";

const team = { id: "team", name: "Team", groups: ["team-a", "team-admin"], apiBasePath: "/gateways/team/api" };

afterEach(() => vi.unstubAllGlobals());

describe("tenant configuration", () => {
  it.each([
    { ...team, groups: [] },
    { ...team, apiBasePath: "//other.example/api" },
    { ...team, apiBasePath: "/gateways/../api" },
  ])("rejects an invalid tenant definition: %o", (tenant) => {
    vi.stubGlobal("environmentVariables", { TENANTS: JSON.stringify([tenant]) });

    expect(configuredTenants).toThrow();
  });

  it("lets tenants share the controller's API, so the tenant header selects one", () => {
    const shared = { id: "team", name: "Team", groups: ["team-a"] };
    vi.stubGlobal("environmentVariables", {
      TENANTS: JSON.stringify([shared, { ...shared, id: "other" }, { ...team, id: "gateway", apiBasePath: `${team.apiBasePath}/` }]),
    });

    expect(configuredTenants()).toEqual([shared, { ...shared, id: "other" }, { ...team, id: "gateway" }]);
  });

  it("rejects duplicate tenant IDs", () => {
    vi.stubGlobal("environmentVariables", { TENANTS: JSON.stringify([team, { ...team, name: "Again" }]) });

    expect(configuredTenants).toThrow("Tenant IDs must be unique.");
  });
});

describe("tenant selection", () => {
  it("recognizes an exact tenant prefix under the deployed base path", () => {
    vi.stubGlobal("environmentVariables", { BASE_PATH: "/ui" });

    expect(tenantAtPath([team], "/ui/tenants/team/agents")).toBe(team);
    expect(tenantAtPath([team], "/ui/tenants/team-other/agents")).toBeUndefined();
  });

  it("requires at least one exact group match", () => {
    expect(tenantsForGroups([team], ["team-admin"])).toEqual([team]);
    expect(tenantsForGroups([team], ["team"])).toEqual([]);
    expect(tenantsForGroups([team], [])).toEqual([]);
  });
});
