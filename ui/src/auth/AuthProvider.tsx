import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { ReactNode } from "react";
import { AuthContext } from "./authContext";
import { isLoginPath } from "./loginRedirect";
import { createOAuth2ProxyAuthSource } from "./oauth2ProxyAuthSource";
import {
  clearReauthenticationAttempt,
  startReauthentication,
} from "./reauthenticate";
import { SESSION_REJECTED_EVENT, UNSECURED } from "./types";
import type { AuthResult, AuthSource } from "./types";

interface AuthProviderProps {
  /** Defaults to oauth2-proxy. Swap here to move to a backend `/api/me`. */
  source?: AuthSource;
  children: ReactNode;
}

export function AuthProvider({ source, children }: AuthProviderProps) {
  const authSource = useMemo(
    () => source ?? createOAuth2ProxyAuthSource(),
    [source],
  );

  // Starts `unsecured`, which is both the safe default and the correct answer
  // for the overwhelmingly common local case, so nothing has to special-case
  // the window before the first resolution lands.
  const [result, setResult] = useState<AuthResult>(UNSECURED);
  const [isResolving, setResolving] = useState(true);
  const [reloadToken, setReloadToken] = useState(0);
  const resolving = useRef(true);

  // Flipped here rather than inside the effect: the effect's job is to start
  // the request, and re-entering the resolving state is something the caller
  // does, not something the render does.
  const refresh = useCallback(() => {
    if (resolving.current) return;
    resolving.current = true;
    setResolving(true);
    setReloadToken((n) => n + 1);
  }, []);

  useEffect(() => {
    // Stale results are discarded with a flag rather than by aborting the
    // request. StrictMode mounts, unmounts and remounts in development, so an
    // abort on cleanup cancels the first probe every time — and the browser
    // logs each cancelled request as `net::ERR_FAILED`, a console error for
    // something that is not a failure. One small GET is cheaper than that
    // noise, and cheaper than the flaky test it caused.
    let active = true;

    void authSource.resolve().then((next) => {
      // `resolve` never rejects, so there is no error branch to handle — an
      // unreachable source has already been reported as `unsecured`.
      if (!active) return;
      resolving.current = false;
      setResult(next);
      setResolving(false);
    });

    return () => {
      active = false;
    };
  }, [authSource, reloadToken]);

  useEffect(() => {
    const restore = (event: PageTransitionEvent) => {
      if (event.persisted) refresh();
    };
    window.addEventListener("focus", refresh);
    window.addEventListener("pageshow", restore);
    window.addEventListener(SESSION_REJECTED_EVENT, refresh);
    return () => {
      window.removeEventListener("focus", refresh);
      window.removeEventListener("pageshow", restore);
      window.removeEventListener(SESSION_REJECTED_EVENT, refresh);
    };
  }, [refresh]);

  // The login page waits for a click. A rejected session on a protected page
  // can restart sign-in once within the redirect guard's window.
  useEffect(() => {
    if (isResolving) return;

    if (result.status === "authenticated") {
      clearReauthenticationAttempt();
      return;
    }

    if (result.status === "expired" && !isLoginPath(window.location.pathname)) {
      startReauthentication();
    }
  }, [isResolving, result.status]);

  const value = useMemo(
    () => ({ ...result, isResolving, refresh }),
    [result, isResolving, refresh],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}
