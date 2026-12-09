# kagent UI

React + TypeScript, built with Vite. Routing is React Router, data fetching is
SWR, components are Ant Design styled with Emotion, and the UI is extensible
through named extension points — see
[docs/app-extensions.md](./docs/app-extensions.md).

Node is pinned in [`.nvmrc`](.nvmrc). Yarn 4 is committed in `.yarn/releases`, and any `yarn` on your PATH runs it.

## Running locally

By default, the UI connects to a live backend. Run the following commands from
the `ui` directory:

```bash
yarn install
```

The quickest way from nothing to this app running on real data is
[`scripts/setup-cluster`](../scripts/setup-cluster/README.md). One command builds a Kind
cluster, installs **this checkout** on it, and leaves an agent there to talk to:

```bash
../scripts/setup-cluster/setup-cluster.sh     # ~20 min, mostly image builds
```

It ends by holding two port-forwards open — the UI on `8080` and the controller on
`8083` — so the dev server needs no configuration at all. Keep that terminal
running. In another terminal, from the `ui` directory, start the dev server:

```bash
yarn dev          # http://localhost:8001
```

For any other way of getting kagent running — an existing cluster, a different install —
see [DEVELOPMENT.md](../DEVELOPMENT.md), and forward the controller yourself:

```bash
kubectl -n kagent port-forward svc/kagent-controller 8083:8083
```

Either way `8083` is where the proxy looks, so neither case needs a `.env` entry. Two
settings change that when you want them to: `KAGENT_UI_DEV_CONTROLLER_URL=http://127.0.0.1:8080`
sends the proxy through the UI pod's nginx instead, which is the hop a deployed build
takes; and `KAGENT_UI_API_BASE_URL` calls a backend directly, bypassing the proxy.

Which backend is serving is decided in exactly one place, `src/api/config.ts`.
Nothing above the data layer knows or cares.

### Driving states in mock mode

To use the in-browser mock backend, start the dev server with mock mode enabled.
**No cluster is required.**

```bash
KAGENT_UI_ENABLE_MOCK=true yarn dev # http://localhost:8001
```

To keep mock mode enabled across runs, copy [`.env.example`](.env.example) to
`.env` and uncomment `KAGENT_UI_ENABLE_MOCK=true`.

With mock mode enabled, append `?mock=<scenario>` to any route to force a state
that is otherwise hard to reach by hand:

| Scenario | Effect |
| --- | --- |
| `ok` | normal data (the default) |
| `empty` | every collection comes back empty |
| `error` | requests fail, so error handling is visible |
| `slow` | responses are delayed, so loading states are visible |

The choice persists across in-app navigation, e.g. `/agents?mock=error`.

To return to a live backend, stop the dev server and unset `KAGENT_UI_ENABLE_MOCK`
or set it to `false` in your shell and `.env`, then start it again with `yarn dev`.

### Deployment settings

Settings an operator configures per deployment cannot travel in the bundle — the
bundler inlines `import.meta.env` at build time, which would freeze the chart's
values as of the image build. They arrive on `window.environmentVariables`
instead, rendered from the pod's environment by the `entrypoint/` program on every start
and loaded by a script tag ahead of the app, so they are readable synchronously
by the first module that runs. `src/env.ts` lists them; `.env.example` documents
setting them locally.

That synchronous delivery is load-bearing rather than incidental: the API base URL
is a module-level constant, so there is no point early enough for an awaited fetch
to have landed.

| Setting | Effect |
| --- | --- |
| `KAGENT_UI_API_BASE_URL` | where the browser calls the API (default `/api`) |
| `KAGENT_UI_ENABLE_MOCK` | `true` serves the whole API from in-browser fixtures |
| `KAGENT_UI_SSO_REDIRECT_PATH` | where "Sign in with SSO" sends the browser |
| `KAGENT_UI_SSO_REQUIRED` | `true` requires a proxy session before displaying the application |
| `KAGENT_UI_SSO_USERINFO_PATH` | where the UI reads the proxy session (default `/oauth2/userinfo`) |
| `KAGENT_UI_SSO_SIGN_OUT_PATH` | where the UI ends the proxy session (default `/oauth2/sign_out`) |
| `KAGENT_UI_TENANTS` | JSON array of tenant definitions. Helm renders this from `ui.tenants`. |
| `KAGENT_UI_STREAM_TIMEOUT_MS` | conversation stream inactivity timeout |

`KAGENT_UI_ENABLE_MOCK` is a development setting. The release image deliberately ships no
mock backend, so a built bundle logs a warning and uses the real API rather than
entering a mode it cannot serve.

### OIDC and tenants

Use the chart's [OIDC proxy configuration](../docs/architecture/oidc-proxy-authentication.md)
to connect your identity provider. The bundled oauth2-proxy automatically requires
a browser session. For an external proxy, set `ui.auth.required: true` and configure
`ui.auth.ssoRedirectPath`, `ui.auth.userInfoPath` and `ui.auth.signOutPath` as needed.
Serve the session endpoint on the UI origin and return the user's identity and a
`groups` array. Sign-out clears the proxy session and returns the user to `/login`.
The upstream identity provider may retain its own session.

Configure `ui.tenants` to offer a tenant picker. Each tenant is visible when at
least one of its configured groups matches a group returned by the proxy.

```yaml
ui:
  tenants:
    - id: team-a
      name: Team A
      groups: [kagent-team-a]
    - id: team-b
      name: Team B
      groups: [kagent-team-b]
```

The UI sends the chosen tenant's `id` in the `X-Kagent-Tenant` header of every API
call. A shared controller configured with `config.server.auth.oidcTenantAccess`
then narrows each request to the grants with the same `tenant` ID, and the
namespace picker shows only that tenant's namespaces.
[Shared controller configuration](../docs/architecture/oidc-proxy-authentication.md#oidc-groups-on-a-shared-controller)

A tenant can instead have its own backend with `apiBasePath`, an origin-relative
path. Configure the public gateway to authenticate each request and route
gRPC-Web on that path to the tenant's backend, for example forwarding
`/backends/team-a/api/<service>/<method>` as `/api/<service>/<method>`. The
controller or the gateway must enforce tenant access on every request. The
browser's group check only controls which tenants it displays.

Each tenant has a bookmarkable UI prefix such as `/tenants/team-a/`. Serve these
paths through the UI's existing SPA fallback and authentication proxy. If the UI
has a `ui.basePath`, it prefixes the tenant's UI URL. Switching tenants opens the
destination tenant's dashboard with a fresh application cache.

When the controller reports configuration as managed as code, the UI hides the
create, copy, edit and delete actions for configuration resources, and a direct
link to one of their forms explains where the change is made instead.

In mock mode (`KAGENT_UI_ENABLE_MOCK`), the UI does not require an SSO session.
`?auth=` chooses the mock session, and `?configuration=read-only` makes the mock
controller report configuration as managed as code.

## Checks

```bash
yarn typecheck    # tsc
yarn lint         # eslint
yarn test         # unit tests (vitest)
yarn test:pw      # end-to-end tests (playwright)
```

The end-to-end suite runs against the mock backend and needs **no cluster, no
port-forward, and no provider credentials**. See
[playwright/README.md](./playwright/README.md), and
[playwright/DEFERRED.md](./playwright/DEFERRED.md) for coverage not yet ported.

## Layout

| Path | Contents |
| --- | --- |
| `src/api/` | data layer — typed domain models, SWR hooks, the conversation client interface |
| `src/mocks/` | in-browser mock backend and its fixtures |
| `src/pages/` | one module per route |
| `src/components/Structure/` | app shell — header, sidebar, page frame |
| `src/appExtensions/` | extension framework, and a worked example |
| `src/theme/` | design tokens, in one place so styling can be overridden |
| `playwright/` | end-to-end suite |
