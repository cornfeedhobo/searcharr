# Feature Specification — Searcharr deployment artifacts

**Feature** `002-deployment-artifacts` · **Created** 2026-12-23 · **Status** Draft

**Input** Define Searcharr’s deployment artifacts using the conventions of
[Cilium Knock Controller at b307fc4aef68](https://github.com/jacobeatsspam/cilium-knock-controller/tree/b307fc4aef68b681ab90a825a05dc8e799bf5615).

An operator should be able to choose a release once, install it on either supported
architecture, and verify what is running. A maintainer should be able to publish
that release without moving anyone who follows development builds to a different revision.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Install and verify a release (Priority: P1)

As an operator, I want a standalone executable or a container image for my host,
with a way to check its origin before I supply credentials.

**Why this priority** Every deployment depends on a working, identifiable build.

**Independent Test** Use a sample release and its installation guide on both supported
architectures. Verify the downloads, inspect the version offline, then start each
form against a disposable database and sign in.

**Acceptance Scenarios**

1. **Given** release `v1.2.3`, **when** I select either architecture, **then** I can verify the executable against the published checksum and it matches the executable inside that platform’s image byte for byte.
2. **Given** no configuration or network access, **when** I request the version of a local, development or release build, **then** I see the expected version and revision without starting the service.
3. **Given** a modified download, **when** I follow the verification instructions, **then** verification fails before installation.
4. **Given** valid settings, **when** I start either form, **then** the sign-in page and dashboard work without a source checkout, external web assets or a media mount.
5. **Given** a release image, **when** I inspect its metadata, **then** the source, version and revision agree with the release and any license declaration matches Searcharr’s own license.

---

### User Story 2 - Deploy and replace one instance safely (Priority: P1)

As an operator, I want to use Compose, Kustomize or Helm with my own credentials
and keep my library settings and progress through upgrades.

**Why this priority** Starting two schedulers or switching to an empty database can repeat work.

**Independent Test** Use a local image and the checkout examples. Exercise each
method separately with a saved connection and progress record. Replace the
service and verify that the same records remain.

**Acceptance Scenarios**

1. **Given** a fresh checkout, **when** I follow the Compose guide with the required passwords, **then** the database becomes healthy before Searcharr starts and the UI is available on loopback. Missing passwords prevent startup.
2. **Given** the previous root Compose deployment, **when** I follow the move instructions, **then** the new deployment uses the original database volume, project identity and secret settings without copying credentials into tracked files.
3. **Given** an existing database and Secret, **when** I install either cluster package, **then** one instance serves traffic inside the chosen namespace. Replacement stops the previous instance first. Uninstall leaves the database and Secret intact.
4. **Given** a local image, private registry or pinned digest, **when** I override the image and namespace, **then** the resulting workload uses the exact selection and its Service reaches only that installation.
5. **Given** an unavailable database with ownership retained, **when** readiness fails, **then** the instance leaves the ready endpoints and the process stays alive. Readiness recovers with storage. An offline media app alone leaves the service ready.

---

### User Story 3 - Publish a consistent release (Priority: P1)

As a maintainer, I want the publication rules to distinguish a tested development
build from a numbered release so operators can deliberately follow either.

**Why this priority** A moving release or mismatched chart can silently install the wrong build.

**Independent Test** Exercise the publication matrix with simulated events and
disposable destinations. Compare versions, revisions, checksums and image digests.

**Acceptance Scenarios**

1. **Given** two successful pushes to `main`, **when** the older run finishes or reruns last, **then** its commit image is available and `latest` still identifies the current tip.
2. **Given** a new valid release tag, **when** all checks pass, **then** both release image tags resolve to one multi-platform digest, the chart selects that release and all four release files are available with release notes. The tag leaves `latest` unchanged.
3. **Given** a failed pre-publication check, deleted reference, invalid tag or validation-only event, **when** the run ends, **then** no release, package, image alias or chart index changes.
4. **Given** an existing release, **when** a maintainer attempts to reuse its version for different contents, **then** publication fails and the original files and references remain usable.
5. **Given** an interrupted publication, **when** I inspect the failure and resume with the same artifacts, **then** I can identify the unfinished destinations and complete the release without changing previously published bytes.
6. **Given** a published release, **when** its catalog refresh fails, **then** the release remains usable, the previous catalog stays available and a dedicated rebuild can finish publication without rewriting release artifacts.

---

### User Story 4 - Find and install an older chart (Priority: P2)

As a cluster operator, I want to find an exact chart version through any
distribution channel and see how to reach the service after installation.

**Why this priority** Operators need repeatable installs even after newer releases appear.

**Independent Test** Publish two fixture versions, rebuild the catalog, then
retrieve the older version from all advertised locations.

**Acceptance Scenarios**

1. **Given** two releases, **when** I browse or search the catalog, **then** both versions are available and the newest download appears first.
2. **Given** a selected version, **when** I fetch its archive from the release, GHCR or chart repository, **then** all three downloads match the same checksum and default to the same release image.
3. **Given** an incomplete or mislabeled chart, **when** I rebuild the catalog, **then** the previous catalog remains available and the error identifies the affected version.

### Edge Cases

- A release tag with a leading zero, suffix, missing component or build metadata is invalid. A branch named `v1.2.3` is still a branch.
- A digest takes precedence over a tag. A private package requires documented pull credentials until its visibility permits anonymous access.
- Dotted release names and invalid name overrides fail with actionable guidance. Long valid names remain distinct after shortening. Different base and release pairs that join to the same text must produce distinct names. A numeric namespace such as `123` keeps its exact spelling.
- Changing the Compose working directory can change the project name and volume. An operator using a custom project name must be able to retain it.
- If publication stops partway through, report the missing outputs. Recovery must preserve already published contents and must never advertise a missing chart.

## Requirements *(mandatory)*

### Functional Requirements

#### Artifact names and identity

For the canonical repository, `V` means the numeric version without the leading
`v` and `SHA` means the full source commit ID. Examples use `V=1.2.3`.

| Deliverable | Operator-visible convention |
| --- | --- |
| Release | `https://github.com/cornfeedhobo/searcharr/releases/tag/v1.2.3` with title `Searcharr v1.2.3` and generated notes |
| Linux executables | `searcharr-1.2.3-linux-amd64` and `searcharr-1.2.3-linux-arm64` |
| Container image | `ghcr.io/cornfeedhobo/searcharr` for Linux AMD64 and ARM64 |
| Chart archive | `searcharr-1.2.3.tgz` containing chart `searcharr` |
| Verification file | `SHA256SUMS` covering exactly the two executables and chart archive by filename |
| OCI chart | `oci://ghcr.io/cornfeedhobo/searcharr/helm` at version `1.2.3` |
| Indexed chart repository | `https://cornfeedhobo.github.io/searcharr/` with `index.yaml` and versioned archives |

- **FR-001** Each release MUST provide the four named files and both image platforms above. The downloadable executables MUST match those shipped in the corresponding images. Verify all three checksums before publishing the release.
- **FR-002** The executable and image MUST support `--version` without credentials, storage or a running server. Print `searcharr V (commit SHA)` and exit successfully. Local builds default to `searcharr dev (commit unknown)`. Development builds use `dev` and the full commit. The running service MUST report the same version.
- **FR-003** Image metadata MUST identify Searcharr, its source repository, version and revision. When Searcharr declares a license, identify it in the image metadata and include its text in the image and chart archive. Preserve the bundled asset notices. Each build MUST include the web UI and support configured time zones and verified outbound TLS.

#### Deployment packages

- **FR-004** The checkout MUST provide `deploy/compose/compose.yaml` with a sibling `.env.example` and an ignored local `.env`, `deploy/kustomize` as a directly usable base, an example under `deploy/overlays/`, and `deploy/helm` with chart metadata, default values, an installation guide and post-install instructions.
- **FR-005** Compose MUST default to project `searcharr`, build from the checkout, support a documented published-image alternative, restart unless stopped, and bind `127.0.0.1:8000` by default. Preserve the PostgreSQL 17 service, persistent `data` volume and database startup check. The guide MUST cover migration from the root files, verification of the original project and effective writable database mount before startup and recovery using the previous deployment.
- **FR-006** Both cluster packages MUST provide one Searcharr Deployment using `Recreate` and an internal Service on port 8000 by default. Use an existing PostgreSQL database. Read `DATABASE_URL` and `AUTH_PASSWORD` and, when supplied, `SECRET_KEY` from an operator-owned Secret named `searcharr` by default in the workload namespace. Keep actual credentials out of manifests and chart values. Preserve the [documented configuration defaults](../../README.md#run-from-source). Missing required credentials MUST prevent a working deployment.
- **FR-007** All container deployments MUST run Searcharr as non-root with a read-only root filesystem, all capabilities dropped, privilege escalation disabled and at least 11 minutes of shutdown grace. Cluster deployments MUST use the runtime default security profile. No deployment may require media mounts, cluster administration privileges or embedded credentials.
- **FR-008** Cluster readiness MUST follow [Searcharr readiness](../001-automate-media-search/contracts/http.md#readiness). Compose MUST use the image’s `--healthcheck` to test the local service. It MUST succeed for a responsive process, fail within three seconds when unreachable, and never start a scheduler or require credentials. Liveness MUST remain independent of database queries. Ownership loss MUST allow the service to exit and restart.
- **FR-009** The source chart MUST use chart version `0.0.0` and application version `latest`. Both source cluster packages default to the development image tagged `latest`. A published chart MUST set both versions to `V` and default to the numeric image tag `V`. Support repository, tag and digest overrides. Demonstrate namespace and image customization in an overlay without editing the base.
- **FR-010** Helm MUST support `nameOverride`, `existingSecret`, image pull policy and pull secrets, application settings, extra environment entries, Service type and port, and resource limits and requests. Defaults MUST work with a pre-existing `searcharr` Secret. Resource names and selectors MUST distinguish releases, avoid repeating a matching chart and release name, and satisfy the naming edge cases above. Installation notes MUST show the rollout check and actual Service address.

#### Publication and discovery

- **FR-011** Publication MUST follow this matrix after successful validation. A release tag is exactly `vMAJOR.MINOR.PATCH` with three unsigned decimal components and no leading zeros except `0`.

| Event | Permitted publication |
| --- | --- |
| Push to `main` | Publish the immutable `sha-<full-commit-sha>` image. Serialize `latest` promotion and check the live `main` tip immediately before the write, including reruns. Skip stale candidates. Verify the digest and recheck the tip afterward. Report concurrent changes for reconciliation by the next eligible validated run. |
| Push of a new valid release tag | For `v1.2.3`, image tags `v1.2.3` and `1.2.3` on one digest, OCI chart `1.2.3`, GitHub release and updated chart repository |
| Pull request, other branch, ordinary manual run, deleted ref or other tag | Validation only. Reject malformed release tags. |
| Dedicated manual catalog rebuild | Refresh the chart repository from existing published charts only |

- **FR-012** New image and release publication MUST require passing application and end-to-end checks, verification of each executable’s target architecture, version output, Compose validation, base and overlay rendering, strict chart validation and rendering, and confirmation that the packaged chart selects the intended image. Test with synthetic credentials, isolated storage and simulated media apps. Failed pre-publication checks MUST leave published artifacts unchanged. Both automatic and manual catalog updates MUST verify catalog completeness, published chart metadata, archive checksums, rendering, repository search, downloads and installation before replacing the site. A dedicated manual rebuild uses only previously published artifacts, requires no application regression run, native binary verification, image rebuild or deployment package suite, and MUST have no registry or release write permission.
- **FR-013** Release versions MUST remain fixed. Use a new tag for changed contents. The release notes MUST identify configuration changes and any effect on search eligibility. Partial failures MUST identify unfinished destinations and support completing publication with the original artifacts.
- **FR-014** The chart repository MUST preserve every valid published numeric chart version. Validate chart name and version against the release tag before updating the index. The landing page MUST show repository setup and search instructions, installation guide, index, release notes and direct downloads in descending version order.
- **FR-015** The project deployment guide MUST list artifact locations, verification and executable installation steps, tag behavior, first-publication package visibility, local builds, and all three deployment methods. The chart guide MUST cover checkout, OCI, tarball and indexed installs, existing secrets, local images and digest pins. Document how to back up the database, stop the old instance before switching, check readiness and roll back with compatible data and its matching secret.

### Key Entities

- **Build** — a source revision and version shared by the executable and image for each platform.
- **Release** — a numbered build, its image tags, two executables, one chart archive, checksums and notes.
- **Deployment** — one Searcharr instance associated with an operator’s credentials and persistent database.
- **Chart catalog** — published versions, verified archives and stable download links.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001** An operator following only the release guide can verify and identify the build on both supported architectures before entering credentials. All modified test downloads fail verification.
- **SC-002** All three deployment methods pass a fresh install and a replacement with one active scheduler, zero lost saved records and zero credentials disclosed in distributed files or diagnostic output.
- **SC-003** Every tested release has four downloadable files, matching build identities across both architectures and identical chart bytes at all three download locations.
- **SC-004** Across the publication matrix, failed pre-publication validation and ineligible events produce zero changes to published artifacts. Interrupted publication preserves all completed immutable artifacts and can resume using the original verified inputs. Replaying an older run never moves the development default backward.
- **SC-005** After two releases and a catalog rebuild, an operator can locate, verify and install either version from either chart channel using only the published instructions.

## Assumptions

- The local build convention is `make build` producing `bin/searcharr`, with optional `VERSION` and `REVISION` overrides. The same version inputs apply to local images.
- The canonical project is `cornfeedhobo/searcharr` with `main` as its development branch. Package visibility and site hosting are repository-owner settings. Examples use illustrative versions.
- Compose retains its bundled database. Cluster and standalone operators provide their own PostgreSQL service. Use one deployment method per database at a time.
- The reference supplies distribution conventions. Its Cilium resources, gateway bootstrap, authorization proxy, cross-namespace permissions and cluster credentials have no role in Searcharr.
- Searcharr uses the [MIT License](../../LICENSE). Image metadata and release packages follow that declaration.
- This feature covers deployment and publication. Search behavior, database schema, external routing, managed databases and additional platforms are outside scope.
