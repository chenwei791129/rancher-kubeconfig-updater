---
status: accepted
---

# Log in via `/v1-public/login`, fall back to `/v3-public` on 404

Rancher v2.13 added `POST /v1-public/login`; from v2.14 the old `/v3-public/...?action=login` endpoints are deprecated and an admin can switch them off with the `v3-public` feature flag. This tool must keep working on Rancher v2.12 and older, which only have `/v3-public`, so login tries `/v1-public/login` first and retries on the `/v3-public` endpoint only when the response is 404. Detection is automatic; there is no flag or environment variable to choose the endpoint.

## Considered Options

- **v1 only**: rejected, it drops Rancher v2.12 and older.
- **A flag / env to pick the endpoint**: rejected, it makes every user track their Rancher version.
- **Fall back on any non-201**: rejected, a wrong password answers 401 on the new endpoint, so the bad password would be sent twice and could speed up an LDAP lockout.
- **Probe `GET /v1-public/authproviders` first**: not needed. Tracing the Rancher v2.12.3 router shows an unauthenticated non-browser request to an unknown `/v1-public/*` path falls through to a plain 404, so the status code is unambiguous.

## Consequences

- On Rancher v2.12 and older every login costs one extra request that returns 404.
- Out of scope: Rancher v2.14 also announced that legacy v3 tokens (`/v3/tokens`, and the tokens inside generated kubeconfigs) will be removed in a future release in favour of `ext.cattle.io`. No removal version is set and no flag disables them yet, so `/v3/tokens`, `/v3/clusters` and `generateKubeconfig` stay as they are until Rancher gives a timeline.
