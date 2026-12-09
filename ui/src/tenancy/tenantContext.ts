import { createContext, useContext } from "react";
import type { Tenant } from "./tenants";

interface TenantSelection {
  active: Tenant;
  available: readonly Tenant[];
}

export const TenantContext = createContext<TenantSelection | null>(null);

export function useTenant() {
  return useContext(TenantContext);
}
