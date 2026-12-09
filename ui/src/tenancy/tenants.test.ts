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

  it("rejects duplicate API paths after normalizing trailing slashes", () => {
    vi.stubGlobal("environmentVariables", {
      TENANTS: JSON.stringify([team, { ...team, id: "other", apiBasePath: `${team.apiBasePath}/` }]),
    });

    expect(configuredTenants).toThrow("Each tenant must have its own API path.");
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
