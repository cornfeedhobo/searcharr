# Deployment artifact research

[Feature 002](spec.md) · 2026-12-23 · Phase 0

The reference is [Cilium Knock Controller at b307fc4aef68](https://github.com/jacobeatsspam/cilium-knock-controller/tree/b307fc4aef68b681ab90a825a05dc8e799bf5615).
Its [deployment examples](https://github.com/jacobeatsspam/cilium-knock-controller/tree/b307fc4aef68b681ab90a825a05dc8e799bf5615/deploy)
and [publication workflow](https://github.com/jacobeatsspam/cilium-knock-controller/blob/b307fc4aef68b681ab90a825a05dc8e799bf5615/.github/workflows/cicd.yml)
define the visible conventions. These decisions adapt them to Searcharr.

## Build once and verify both architectures

**Decision** Use the same `make build` entry point locally and in the [Dockerfile](../../Dockerfile).
Generate browser assets with the host toolchain before setting the service target.
Export the final filesystems and multi-platform OCI image from one Buildx invocation.
Test the actual artifacts on native Linux AMD64 and ARM64 runners.

**Rationale** The [asset generator](../../internal/web/assets/main.go) runs a host executable and checks the matching Go runtime. Applying target variables to that step breaks cross-builds.
[Multiple exporters](https://docs.docker.com/build/exporters/#multiple-exporters) and [platform directories](https://docs.docker.com/build/exporters/local-tar/) give us the image and its two executables together.
[Hosted Linux runners](https://docs.github.com/en/actions/reference/runners/github-hosted-runners) support both architectures.

**Alternative considered** Separate release builds could drift from the image. Inspecting binary headers alone would miss runtime and embedded asset failures.

## Check the process and storage separately

**Decision** Handle both CLI flags before configuration. For `--healthcheck` use a direct loopback `HEAD /login` with a total timeout below three seconds. Keep `/api/health` for readiness.

**Rationale** [Login](../../internal/web/instances.go) is [public](../../internal/web/auth.go) and performs no storage query. The [readiness handler](../../internal/web/server.go) deliberately returns 503 during a query outage. [Kubernetes probe behavior](https://kubernetes.io/docs/concepts/configuration/liveness-readiness-startup-probes/) lets us withdraw traffic without restarting the scheduler.

**Alternative considered** A TCP dial can succeed while the HTTP handler is stalled. A new liveness route would expand the existing access contract.

## Retain deployment identity

**Decision** Move the Compose example to `deploy/compose` with an explicit project default. Keep the old service keys and volume. Require the migration guide to compare the actual database mount with the resolved target before starting anything.

**Rationale** The [Compose project name](https://docs.docker.com/compose/how-tos/project-name/) can depend on the directory. `-p` preserves custom projects, while [interpolation precedence](https://docs.docker.com/compose/how-tos/environment-variables/variable-interpolation/) can change effective credentials even with a supplied environment file.

**Alternative considered** An external-only volume would impose manual provisioning on a clean install. Two maintained Compose definitions would diverge.

## Keep cluster state operator-owned

**Decision** Both cluster packages use a namespace-local workload and Service, an existing Secret and external PostgreSQL. Use one replica, Recreate, 660 seconds of shutdown grace, a 900-second progress deadline and a 16-minute rollout wait.

**Rationale** The [service](../../cmd/searcharr/main.go) drains long searches and the [database owner](../../internal/store/postgres.go) excludes competing processes. [Recreate](https://kubernetes.io/docs/concepts/workloads/controllers/deployment/#recreate-deployment) governs upgrades. Manual deletion or a switch between deployment methods can still overlap. Keep the ownership lock and require a stop-first handoff.

**Alternative considered** Rolling replacements would contend for ownership. Packaging database storage or copying controller RBAC would give an application release control of unrelated resources.

## Keep the literal chart path and identical downloads

**Decision** Package once. Use [ORAS with Helm media types](https://oras.land/docs/commands/oras_push/) to publish at the literal `/helm` repository. Retrieve and verify the original layer for the [repository index](https://helm.sh/docs/helm/helm_repo_index/). Test both install paths with actual Helm clients.

**Rationale** [Helm push](https://helm.sh/docs/topics/registries/) appends the chart name. The required path ends in `helm` while the chart name is `searcharr`. The archive hash covers the layer bytes, distinct from the registry manifest digest.

**Alternative considered** Adding `/searcharr` to the OCI URL changes the public interface. Repackaging from a checkout can change archive bytes and lose older versions.

## Recover incomplete releases without overwrites

**Decision** Stage immutable inputs before any external write, retain them across the [workflow rerun window](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/re-run-workflows-and-jobs), and [copy OCI layouts by digest](https://oras.land/docs/commands/oras_cp/). Reconcile destinations before writing. Publish a verified draft release, then deploy a fully validated catalog. Serialize competing writers with [queued concurrency groups](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/control-workflow-concurrency).

**Rationale** [GitHub release immutability](https://docs.github.com/en/code-security/concepts/supply-chain-security/immutable-releases) can protect published assets. Registry tags and Pages have separate lifecycles. Re-reading remote digests after interruptions distinguishes successful writes from missing ones.

**Alternative considered** The reference's short-lived, replaceable build handoff and unconditional publish steps cannot guarantee identical retries. A separate release database would duplicate the existing artifact store.

## Ownership and licensing

**Decision** Preserve [browser notices](../../internal/web/static/NOTICE). Include a project license and matching image identifier only when the owner declares them. Keep source URLs and package visibility instructions specific to Searcharr.

**Rationale** The initial checkout had no project license. The owner later selected the [MIT License](../../LICENSE).

**Alternative considered** Copying its license label would misstate the provenance of Searcharr.

All planning decisions are resolved. Hosting permissions, package visibility and runner access are deployment prerequisites.
