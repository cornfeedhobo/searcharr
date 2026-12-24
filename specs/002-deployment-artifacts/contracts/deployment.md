# Deployment contract

[Feature 002](../spec.md) · Stories 1 and 2 · [Validation](../quickstart.md)

## Process and probes

| Invocation | Result |
| --- | --- |
| `searcharr --version` | Print one line, `searcharr V (commit SHA)`. Exit 0. Use `dev` and `unknown` for an unstamped local build, `dev` and the full commit for development, or the numeric release and full commit. |
| `searcharr --healthcheck` | Send `HEAD http://127.0.0.1:8000/login` directly with a two-second total timeout. Exit 0 only for 200. Fail within three seconds on refusal, redirect, timeout or other status. |
| `searcharr` | Keep the [startup and recovery rules](../../../README.md#availability-and-recovery). Report the same version via [readiness](../../001-automate-media-search/contracts/http.md#readiness). |

The image entrypoint is `/searcharr`. Both flags exit before loading configuration,
opening storage or starting workers. The probe bypasses proxies and redirects,
sends no credentials and emits no response body or environment on error.
Test the public login handler with storage unavailable. Leave management access,
origin checks and authentication unchanged.

Use `/searcharr --healthcheck` for Compose health and Kubernetes liveness.
Set probe timeouts to three seconds so the two-second HTTP timeout can fire.
Readiness uses `GET /api/health` on port 8000. A query outage with ownership
intact gives 503 and removes ready endpoints without restarting the process.
A media app outage alone leaves readiness at 200. Ownership loss terminates the
process and the runtime restarts it. Allow cold startup before enforcing liveness.

## Shared runtime

- Run Searcharr as `65532:65532` with a read-only root, all capabilities dropped,
  no privilege escalation and at least 660 seconds from SIGTERM to forced termination.
  Keep PostgreSQL storage writable. No media or download mounts.
- Preserve the [configuration defaults](../../../README.md#run-from-source).
  Require a database. Require a nonempty `AUTH_PASSWORD` unless the operator
  sets `AUTH_DISABLED=true` behind an authenticating proxy. Keep an external
  `SECRET_KEY` stable when present. A previously required key cannot be omitted.
- Never embed credentials in distributed artifacts, example values or test evidence.
  Keep private environment files outside the build context and out of version control.
  Do not log resolved Compose configuration or Secret contents.

## Compose

Move the root files together into `deploy/compose/`. Default project `searcharr`
builds service `searcharr` from `../..`, publishes `127.0.0.1:8000:8000` and waits
for `db` to pass `pg_isready`. Use `restart: unless-stopped` on both services
and `stop_grace_period: 11m` on the app. Preserve `postgres:17-alpine`, user and
database `searcharr`, and `data:/var/lib/postgresql/data`. Require a URL-safe
`POSTGRES_PASSWORD` at interpolation. Searcharr validates `AUTH_PASSWORD` at
startup according to `AUTH_DISABLED`. Keep the private `.env` ignored.

Document a published-image override for service `searcharr` using the
[release image](release.md), an explicit pull and `up --no-build` with the same
file list and project. Keep the database and environment unchanged.

### Move or revert an existing installation

1. Before switching checkouts, identify the running `db` container using the
   original Compose invocation. Record its Compose project label and the volume
   name mounted at `/var/lib/postgresql/data`. Save the old definition, image,
   private environment file and any external key separately. Back up PostgreSQL.
2. Remove conflicting shell overrides. Use the original `-p` and explicit
   `--env-file` for every operation. Confirm the original project, the physical
   volume name and its existence. Run the [preflight comparison](../quickstart.md#compose-move)
   with the same Compose files and overrides used for startup. Require exactly
   one writable `db` mount at `/var/lib/postgresql/data` of type `volume`
   sourced from `data`. Stop on a missing, ambiguous, read-only or different
   mount. Never initialize an empty replacement.
3. Stop the old app, wait for exit, take a final consistent backup and retain
   the database. Start the replacement with the same identity. Verify readiness,
   saved connections, progress and sole ownership. Never use `down -v` for a move.
4. For rollback, stop the replacement first. Resume the prior deployment with
   compatible data and matching key. Restore a verified backup into separate
   storage if the schema has changed incompatibly. Account for later upstream
   actions before resuming scheduling. Apply the same handoff to cluster moves.
   Document which [in-memory guards](../../../README.md#availability-and-recovery)
   reset on restart. Check upstream queue, command and history state before
   retrying any action with an uncertain result.

## Kubernetes

Both packages create exactly one `apps/v1` Deployment and one `v1` Service.
Use one replica, `Recreate`, `terminationGracePeriodSeconds: 660`,
`progressDeadlineSeconds: 900`, `RuntimeDefault` seccomp, `runAsNonRoot` and
`automountServiceAccountToken: false`. Use a 16-minute rollout wait. Keep the
database ownership lock as the final guard during manual pod replacement.
Default to ClusterIP port 8000 targeting the named `http` container port 8000.
No database, volumes, RBAC, namespace creation or Secret ownership.

Reference the namespace-local `searcharr` Secret with required `DATABASE_URL`
and optional `SECRET_KEY` and `FORWARDED_ALLOW_TOKEN`. Require `AUTH_PASSWORD`
when built-in login is enabled. Missing required values
must prevent readiness. Deleting either package leaves credentials and data intact.

**Kustomize** Render `deploy/kustomize` directly into `default` with image
`ghcr.io/cornfeedhobo/searcharr:latest`. The `deploy/overlays/local`
example changes the namespace to `searcharr-demo`, image to `searcharr:local`
and pull policy to `Never`. Show the `images` digest field for pinning and how
to add an image pull Secret. Keep selectors consistent across transformations.

**Helm** Use `deploy/helm` with chart name `searcharr`, API version `v1`,
source version `0.0.0` and app version `latest`. See [release packaging](release.md#build-outputs)
for published defaults.

| Values | Contract |
| --- | --- |
| `nameOverride`, `existingSecret` | Empty override uses the chart name. Secret defaults to `searcharr`. |
| `image.repository`, `image.tag` | Default repository `ghcr.io/cornfeedhobo/searcharr`. A repository pinned with `@sha256:<64 hex digits>` wins over the tag. Otherwise use an explicit tag or the app version. Reject malformed pins. |
| `image.pullPolicy`, `imagePullSecrets` | Default `Always` and empty list. Accept namespace-local pull Secret references. |
| `config`, `extraEnv` | Expose the seven nonsecret settings in the README by environment name. Quote rendered values including zero and false. Allow additional environment entries, rejecting duplicate names and overrides of managed settings or credentials. |
| `service.type`, `service.port`, `resources` | Default `ClusterIP`, `8000` and `{}`. Pass through requests and limits. The target port stays `http`. |

Validate base names as lowercase DNS labels starting with a letter, ending in
a letter or digit and at most 63 characters. Reject dotted release names with
a suggested hyphenated form. Use the base once for a matching release, otherwise
form `<base>-<release>`. With no override, keep this name if it fits in 63
characters. For longer default names, keep the first 54 characters. For a
nonempty `nameOverride`, prefix the first 47 characters of the stem with
`custom-`. In both cases trim trailing hyphens, then append `-` and the
first eight lowercase hex digits of the SHA-256 of the compact JSON array
`[base,release]`. Hash the original strings before concatenation or truncation.
Refuse to adopt resources owned by another release, including on a suffix collision.

| Base | Release | Expected resource name |
| --- | --- | --- |
| Default | `searcharr` | `searcharr` |
| Default | `demo` | `searcharr-demo` |
| `a-b` | `c` | `custom-a-b-c-a9504b44` |
| `a` | `b-c` | `custom-a-b-c-a00226e4` |
| `searcharr-tools` | `demo` | `custom-searcharr-tools-demo-35d2bbdc` |
| Default | `tools-demo-35d2bbdc` | `searcharr-tools-demo-35d2bbdc` |
| Overrides with the same first 54 characters | Different releases | Distinct names of at most 63 characters |

Quote namespaces such as `"123"`. Select on stable
`app.kubernetes.io/name` and `app.kubernetes.io/instance` labels for base and
release. Use the same pair on pods, Deployment and Service. Keep versions out of
selectors. Notes must show the exact namespaced rollout command and the rendered
`http://<service>.<namespace>.svc:<port>` address.
