import { Code, ConnectError } from "@connectrpc/connect";
import { describe, expect, it, vi } from "vitest";
import { SESSION_REJECTED_EVENT } from "@/auth/types";
import { fromConnectError } from "./ApiError";

/** How many times converting `error` asked the auth provider to re-check the session. */
function sessionChecks(error: ConnectError): number {
  const listener = vi.fn();
  window.addEventListener(SESSION_REJECTED_EVENT, listener);
  try {
    fromConnectError(error, "AgentService/ListAgents");
  } finally {
    window.removeEventListener(SESSION_REJECTED_EVENT, listener);
  }
  return listener.mock.calls.length;
}

describe("fromConnectError", () => {
  it("re-checks the session when the proxy answers an expired cookie with its own 403 page", () => {
    const proxyPage = new ConnectError("HTTP 403", Code.PermissionDenied, new Headers({ "content-type": "text/html" }));

    expect(sessionChecks(proxyPage)).toBe(1);
  });

  it("re-checks the session when the controller rejects the credentials", () => {
    const rejected = new ConnectError("invalid credentials", Code.Unauthenticated, new Headers({ "grpc-status": "16" }));

    expect(sessionChecks(rejected)).toBe(1);
  });

  it("leaves the session alone when the controller denies one resource", () => {
    const denied = new ConnectError("OIDC tenant access denied", Code.PermissionDenied, new Headers({ "grpc-status": "7" }));

    expect(sessionChecks(denied)).toBe(0);
    expect(fromConnectError(denied, "AgentService/GetAgent").status).toBe(403);
  });
});
