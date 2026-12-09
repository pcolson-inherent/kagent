import { env, withBasePath } from "@/env";

export interface Tenant {
  /** Sent as `X-Kagent-Tenant`; matches the `tenant` of the controller's OIDC grants. */
  id: string;
  name: string;
  groups: string[];
  /** A separate API for this tenant. Unset, the tenant shares `API_BASE_URL`. */
  apiBasePath?: string;
}

export const TENANTS_PATH = "/tenants";

export function tenantBasePath(tenant: Tenant): string {
  return withBasePath(`${TENANTS_PATH}/${tenant.id}`);
}

export function tenantAtPath(tenants: readonly Tenant[], pathname: string): Tenant | undefined {
  return tenants.find((tenant) => {
    const base = tenantBasePath(tenant);
    return pathname === base || pathname.startsWith(`${base}/`);
  });
}

export function tenantsForGroups(tenants: readonly Tenant[], groups: readonly string[]): Tenant[] {
  return tenants.filter((tenant) => tenant.groups.some((group) => groups.includes(group)));
}

export function configuredTenants(): Tenant[] {
  const raw = env("TENANTS");
  if (raw === "") return [];

  let value: unknown;
  try {
    value = JSON.parse(raw);
  } catch {
    throw new Error("KAGENT_UI_TENANTS must be a JSON array.");
  }

  if (!Array.isArray(value) || !value.every(isTenant)) {
    throw new Error("Each tenant needs an id, a name, at least one OIDC group and, if set, an origin-relative API path.");
  }

  // Tenants may share an API path: the controller narrows each request to the
  // tenant named in its `X-Kagent-Tenant` header.
  const tenants = value.map((tenant) =>
    tenant.apiBasePath === undefined ? tenant : { ...tenant, apiBasePath: tenant.apiBasePath.replace(/\/$/, "") },
  );
  if (new Set(tenants.map((tenant) => tenant.id)).size !== tenants.length) {
    throw new Error("Tenant IDs must be unique.");
  }
  return tenants;
}

function isTenant(value: unknown): value is Tenant {
  if (typeof value !== "object" || value === null) return false;
  const { id, name, groups, apiBasePath } = value as Record<string, unknown>;
  return (
    typeof id === "string" && /^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(id) &&
    typeof name === "string" && name.trim() !== "" &&
    Array.isArray(groups) && groups.length > 0 &&
    groups.every((group: unknown) => typeof group === "string" && group.trim() !== "") &&
    (apiBasePath === undefined ||
      (typeof apiBasePath === "string" && /^(?:\/[A-Za-z0-9_-][A-Za-z0-9._~-]*)+\/?$/.test(apiBasePath)))
  );
}
