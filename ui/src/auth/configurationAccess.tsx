/**
 * Whether the reader may change configuration through the UI.
 *
 * A deployment can keep its Agents, templates, models, tools, prompts and policies
 * as code, so they are changed through Kubernetes and never through this app. The
 * controller enforces that on every write; this module only stops the UI from
 * offering a button the controller would refuse. Conversations and schedules are
 * not configuration and are unaffected.
 *
 * Only an explicit "read-only" hides anything. While the answer loads, or when an
 * older controller cannot give one, the controls stay: the controller still
 * decides each write itself, and the answer is cached for the rest of the session,
 * so a read-only reader sees them at most on the first page they open.
 */

import type { ReactNode } from "react";
import { Result } from "antd";
import { apiClient } from "@/api/client";
import { useApiResource } from "@/api/hooks/useApiResource";

/** The row and button kinds that name configuration resources. */
const CONFIGURATION_KINDS = new Set([
  "agent",
  "agent template",
  "harness",
  "model",
  "MCP server",
  "prompt library",
  "egress policy",
  "sandbox template",
]);

export function isConfigurationKind(kind: string): boolean {
  return CONFIGURATION_KINDS.has(kind);
}

/** False once the controller has said that configuration is managed as code. */
export function useConfigurationWritable(): boolean {
  return !useConfigurationAccess().data?.readOnly;
}

function useConfigurationAccess() {
  return useApiResource(["access.configuration"], () => apiClient.access.configuration());
}

/** Renders its children only for a reader who may change configuration. */
export function ConfigurationWrite({ children }: { children: ReactNode }) {
  return useConfigurationWritable() ? children : null;
}

/**
 * Wraps a create or edit page, which a direct link can still reach.
 *
 * Says why rather than redirecting: somebody following a bookmarked "new agent"
 * link should learn where that change is made now.
 */
export function ConfigurationFormRoute({ children }: { children: ReactNode }) {
  if (!useConfigurationWritable()) {
    return (
      <Result
        status="info"
        title="Configuration is managed as code"
        subTitle="Change this resource through Kubernetes, for example in its Git repository."
        data-testid="configuration-read-only"
      />
    );
  }
  return children;
}
