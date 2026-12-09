import { Button, Typography } from "antd";
import { useSearchParams } from "react-router-dom";
import { useAuth } from "@/auth";
import { isLoginPath, loginDestination } from "@/auth/loginRedirect";
import { returnTo, ssoStartUrl } from "@/auth/reauthenticate";
import { AccessCard } from "@/components/Structure/AccessCard";

export function LoginPage() {
  const [params] = useSearchParams();
  const rd = params.get("rd");
  const destination = rd !== null || isLoginPath(window.location.pathname)
    ? loginDestination(rd)
    : returnTo(window.location);
  return <LoginPanel destination={destination} />;
}

export function LoginPanel({ destination, required = false }: { destination: string; required?: boolean }) {
  const { status, user, isResolving, refresh } = useAuth();
  const unavailable = required && status === "unsecured";
  const signedIn = status === "authenticated";

  return (
    <AccessCard title="kagent" testId="login-page">
      {isResolving ? (
        <Typography.Paragraph role="status">Checking your session…</Typography.Paragraph>
      ) : (
        <>
          <Typography.Paragraph>
            {signedIn && `Signed in as ${user?.displayName ?? "your account"}.`}
            {status === "expired" && "Sign in with your organization account to continue."}
            {unavailable && "Unable to verify your sign-in session. Try again or contact your administrator."}
            {status === "unsecured" && !required && "No authentication proxy is configured for this deployment. Anyone who can reach this page can use it."}
          </Typography.Paragraph>
          <Button
            type="primary"
            block
            data-testid="login-submit"
            data-auth-status={status}
            onClick={unavailable
              ? refresh
              : () => window.location.assign(status === "expired" ? ssoStartUrl(destination) : destination)}
          >
            {unavailable ? "Retry" : status === "expired" ? "Sign in with SSO" : "Continue"}
          </Button>
        </>
      )}
    </AccessCard>
  );
}
