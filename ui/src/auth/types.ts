/**
 * `authenticated` supplies an identity. `expired` is an explicit proxy rejection.
 * `unsecured` means the session endpoint did not supply a usable response. Deployments
 * that require SSO keep the workspace closed in either of those last two states.
 */
export type AuthStatus = "authenticated" | "expired" | "unsecured";

/** Who is signed in, normalised across whichever source resolved it. */
export interface AuthUser {
  /** Stable identifier — the proxy's subject, falling back to email. */
  id: string;
  /** Best available label for the header. Never empty. */
  displayName: string;
  email?: string;
  groups?: string[];
}

export interface AuthResult {
  status: AuthStatus;
  /** Non-null only when `status` is `authenticated`. */
  user: AuthUser | null;
}

/**
 * Where authentication state comes from.
 *
 * The seam exists because the endpoint is a decision the deployment may
 * revisit: today it is oauth2-proxy's `/oauth2/userinfo`, which works against
 * the chart as it stands; a backend `/api/me` would need Go changes to the
 * controller. Swapping is writing one more implementation of this interface and
 * changing which one `AuthProvider` is given — no consumer moves.
 */
export interface AuthSource {
  /** Identifies the implementation in diagnostics. */
  readonly id: string;
  /**
   * Resolves the current session.
   *
   * Must never reject. A transport failure resolves as `unsecured`.
   */
  resolve(signal?: AbortSignal): Promise<AuthResult>;
}

/** The `unsecured` result, which is also the safe answer to anything unclear. */
export const UNSECURED: AuthResult = { status: "unsecured", user: null };

export const SESSION_REJECTED_EVENT = "kagent:session-rejected";
