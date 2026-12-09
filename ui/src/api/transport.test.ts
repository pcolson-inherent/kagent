import { createRouterTransport } from "@connectrpc/connect";
import { afterEach, expect, it } from "vitest";
import { SystemService } from "@/generated/kagent/api/v1/system_pb";
import { TENANT_HEADER, registerTenant, serviceClient, setApiTransport } from "./transport";

afterEach(() => setApiTransport(undefined));

it("names the selected tenant on every call, so a shared controller narrows to it", async () => {
  const tenants: (string | null)[] = [];
  setApiTransport(createRouterTransport(({ service }) => service(SystemService, {
    listNamespaces: (_request, context) => {
      tenants.push(context.requestHeader.get(TENANT_HEADER));
      return {};
    },
  })));
  const system = serviceClient(SystemService);

  await system.listNamespaces({});
  const unregister = registerTenant("team-a");
  await system.listNamespaces({});
  unregister();
  await system.listNamespaces({});

  expect(tenants).toEqual([null, "team-a", null]);
});
