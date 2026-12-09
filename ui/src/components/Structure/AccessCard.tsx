import { Card, Typography } from "antd";
import { useTheme } from "@emotion/react";
import type { ReactNode } from "react";

export function AccessCard({ title, children, testId }: { title: string; children: ReactNode; testId?: string }) {
  const theme = useTheme();
  return (
    <main
      data-testid={testId}
      css={{
        minHeight: "100vh",
        display: "grid",
        placeItems: "center",
        padding: theme.space(6),
      }}
    >
      <Card css={{ width: "100%", maxWidth: 400, textAlign: "center" }}>
        <Typography.Title level={3}>{title}</Typography.Title>
        {children}
      </Card>
    </main>
  );
}
