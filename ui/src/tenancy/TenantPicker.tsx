import { Button, Space, Typography } from "antd";
import { ssoSignOutUrl } from "@/auth/reauthenticate";
import { AccessCard } from "@/components/Structure/AccessCard";
import { tenantBasePath, type Tenant } from "./tenants";

export function TenantPicker({ available, hasRequestedTenant }: {
  available: readonly Tenant[];
  hasRequestedTenant: boolean;
}) {
  return (
    <AccessCard title="Choose a tenant">
      {hasRequestedTenant && (
        <Typography.Paragraph role="alert">You do not have access to the requested tenant.</Typography.Paragraph>
      )}
      {available.length === 0 && (
        <Typography.Paragraph>Your account has no assigned tenants. Contact your administrator for access.</Typography.Paragraph>
      )}
      <Space orientation="vertical" align="stretch" css={{ display: "flex" }}>
        {available.map((tenant) => (
          <Button key={tenant.id} href={`${tenantBasePath(tenant)}/`} block>
            {tenant.name}
          </Button>
        ))}
        <Button type="text" href={ssoSignOutUrl()}>Sign out</Button>
      </Space>
    </AccessCard>
  );
}
