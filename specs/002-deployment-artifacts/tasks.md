# Tasks — Searcharr deployment artifacts

**Feature** `002-deployment-artifacts` · [Specification](spec.md) · [Plan](plan.md) · [Research](research.md) · [Data model](data-model.md) · [Deployment contract](contracts/deployment.md) · [Release contract](contracts/release.md) · [Quickstart](quickstart.md)

Paths start at the repository root. Work in ID order except for the [parallel groups](#parallel-execution).
Each `[P]` group writes separate files. Finish a group before its dependents.
Field links use the record and field labels in the model tables, including grouped fields.

FR-012 and the [constitution](../../.specify/memory/constitution.md) require automated checks.
Write each story's Go tests first and confirm they expose the missing behavior.
Use synthetic credentials, simulated media apps and isolated PostgreSQL 17.
Run publication scenarios only against disposable destinations. Keep repository
settings and live publication outside the implementation run.

## Phase 1 — Setup

Prepare the existing Go module and build context.

- [X] T001 [P] Audit `.gitignore` and `.dockerignore` for nested private environment files, host binaries, generated UI files, test data and staged outputs. Preserve tracking of `.env.example` and include the build inputs, notices and any declared license in the Docker context.
- [X] T002 [P] Add `make test` to `Makefile` using the pinned Go toolchain. Preserve module download and verification, host UI generation, native and WebAssembly vet and uncached race tests with Chromium and the existing `TEST_DATABASE_URL` guard.

## Phase 2 — Foundations

Establish the shared validation path before building any story.

- [X] T003 [P] Route the existing read-only application job in `.github/workflows/ci.yml` through `make test`. Retain its PostgreSQL service, isolated browser checks, Compose validation and dual-platform image build until their replacements pass.
- [X] T004 [P] Add `make e2e` in `Makefile` for opt-in Go integration tests in `tests/deployment/` and `tests/release/` as each suite lands. Run packages serially for exclusive ports, allow story selection, propagate failures and keep ordinary race tests independent of Docker and kind. Use the prerequisites in [quickstart.md](quickstart.md).

**Checkpoint** The existing application checks run through Make. The integration entry point can run each story independently as its tests land.

## Phase 3 — US1 · Install and verify a release (P1, MVP)

**Goal** Identify and verify native executables and images before configuration. Covers FR-001, FR-002, FR-003 and the installation portion of FR-015.

**Independent test** On both architectures use a local release fixture and only the guide. Reject altered downloads, compare the executable with its image, check offline identity, start each form separately and sign in away from the checkout. SC-001 and the build portion of SC-003 apply.

### Tests

- [X] T005 [P] [US1] Test local, development and release version output and exit status in `cmd/searcharr/version_test.go` with no credentials, network or database. Assert the normal server reports the same version through readiness when started with valid settings.
- [X] T006 [P] [US1] Test missing or duplicate platforms, attestations, ELF mismatches, differing image files, labels, notices and conditional license handling in `internal/release/build_test.go`. Cover modified downloads, missing, repeated or unsafe checksum names and unexpected files with a fixture chart archive.
- [X] T007 [P] [US1] Exercise the native candidate binary and image in `tests/deployment/build_test.go` using temporary working directories, disposable storage, fake apps and an isolated browser. Check version, sign-in, dashboard, self-contained assets, configured time zone, trusted TLS and rejection of untrusted certificates.

### Implementation

- [X] T008 [P] [US1] Add commit stamping and early `--version` handling to `cmd/searcharr/main.go` before configuration. Use the same version for normal web startup and follow the [process contract](contracts/deployment.md#process-and-probes) for [`Build.full commit`](data-model.md#build-and-release), [`Build.version`](data-model.md#build-and-release).
- [X] T009 [P] [US1] Implement `make build` in `Makefile`. Generate browser assets on the host before applying target settings to the static service build. Pass version and revision to the linker and write `bin/searcharr` per [build outputs](contracts/release.md#build-outputs).
- [X] T010 [US1] Use the shared build in `Dockerfile` with explicit platform and identity inputs. Retain the scratch runtime, CA bundle, non-root user, signal handling, UI notices and conditional license text. Stamp [`Build.Source repository`](data-model.md#build-and-release), [`Image index.version`](data-model.md#build-and-release), [`Image index.source`](data-model.md#build-and-release), [`Image index.revision`](data-model.md#build-and-release), [`Image index.optional license`](data-model.md#build-and-release).
- [X] T011 [US1] Add a candidate target to `Makefile` using a container-backed Buildx builder and one solve for OCI and local platform exports. Have `make e2e` consume a supplied candidate or build a local fixture when absent. Stage the named executables and untouched layout in ignored `dist/` per [`Build.Linux architecture`](data-model.md#build-and-release), [`Image index.Repository`](data-model.md#build-and-release), [`Image index.platform descriptors`](data-model.md#build-and-release).
- [X] T012 [US1] Create the internal Go verification command in `internal/release/main.go` and `internal/release/build.go`. Inspect the OCI index, labels, notices and ELF headers, independently extract each image executable and compare [`Image index.index digest`](data-model.md#build-and-release), [`Build.executable SHA-256`](data-model.md#build-and-release).
- [X] T013 [US1] Implement checksum generation and strict verification in `internal/release/checksums.go` using [artifact names](spec.md#artifact-names-and-identity) and [`Release.two binaries`](data-model.md#build-and-release), [`Release.SHA256SUMS`](data-model.md#build-and-release). Use a fixture archive here and the real packaged archive in US3.
- [ ] T014 [US1] Document local and stamped builds, exact download locations, architecture selection, checksum verification before installation, permissions, offline identification, standalone configuration and image startup in `README.md`. Run T005–T007 on each native platform against the same candidate.

**Native validation pending** T014 and T056 share one remaining check. Run on native ARM64 against the same candidate. See [acceptance results](../../tests/release/acceptance.md) for AMD64 and emulated ARM64 coverage.

**Checkpoint** A maintainer can demonstrate the build with a local fixture. No publishing credentials are needed.

## Phase 4 — US2 · Deploy and replace one instance safely (P1)

**Goal** Preserve operator credentials, ownership and saved work across Compose, Kustomize and Helm installs. Covers FR-004, FR-005, FR-006, FR-007, FR-008, FR-009, FR-010 and the deployment guidance in FR-015.

**Independent test** With a local image, install and replace each method separately. Verify one owner, retained connections, progress and submitted IDs, no repeated command, recovery after a query outage and no exposed secrets. Exercise the old Compose layout too. SC-002 applies.

### Tests

- [X] T015 [P] [US2] Test `--healthcheck` in `cmd/searcharr/healthcheck_test.go` with responsive, stalled, unreachable and redirecting listeners. Measure the failure deadline, set a decoy proxy and assert no credentials, workers, redirects or leaked responses.
- [X] T016 [P] [US2] Capture a sanitized legacy project fixture in `tests/deployment/testdata/legacy/compose.yaml` before the move. In `tests/deployment/compose_test.go` cover fresh build and published-image override, required settings, startup order, loopback, runtime restrictions, default and custom project moves, the [effective mount preflight](quickstart.md#compose-move) and rollback. Reject a missing volume, an unused declaration, another source, a bind mount, the wrong destination and a read-only mount.
- [X] T017 [P] [US2] Add render checks in `tests/deployment/render_test.go` for the base, overlay, strict chart lint and templates. Cover [Kubernetes defaults and overrides](contracts/deployment.md#kubernetes), security, probes, Secret references, local images, pull secrets, digest precedence, invalid pins, environment collisions, dotted and long names, invalid overrides, namespace `123`, distinct selectors and accurate notes. Verify the naming matrix, including `a-b`/`c` versus `a`/`b-c`, the reserved `custom-` prefix and its length limit.
- [X] T018 [P] [US2] Exercise all three methods in `tests/deployment/recovery_test.go` with private Compose projects and a dedicated kind kubeconfig. Install the default and overridden naming regression pair together and verify independent Services. Test refusal to adopt resources owned by another Helm release, missing Secret keys, stop-first replacement, competing startup, retained records and single submission, backup restore with matching and wrong keys, uninstall survival and redaction. Clean up only fixture resources.
- [X] T019 [P] [US2] Simulate storage query failure with ownership intact, recovery, media outage and ownership loss in `tests/deployment/availability_test.go`. Observe process identity, probe results, ready endpoints and restart behavior using the [probe contract](contracts/deployment.md#process-and-probes).

### Implementation

- [X] T020 [P] [US2] Handle `--healthcheck` before configuration in `cmd/searcharr/main.go` and implement the bounded, direct loopback HEAD request in `cmd/searcharr/healthcheck.go`. Keep the existing public login and storage readiness routes unchanged.
- [X] T021 [P] [US2] Move `compose.yaml` and `.env.example` to `deploy/compose/compose.yaml` and `deploy/compose/.env.example`. Apply the [Compose contract](contracts/deployment.md#compose), including relative build context, required interpolation, database startup check, app health, restart, port binding and hardening. Update `.github/workflows/ci.yml` and the existing Compose and environment references in `README.md` in this change. Preserve [`Compose installation.Project name`](data-model.md#deployment), [`Compose installation.service names`](data-model.md#deployment), [`Compose installation.database mount name and destination`](data-model.md#deployment), [`Compose installation.private environment source`](data-model.md#deployment).
- [X] T022 [P] [US2] Create `deploy/kustomize/kustomization.yaml`, `deploy/kustomize/deployment.yaml` and `deploy/kustomize/service.yaml` with the [shared runtime](contracts/deployment.md#shared-runtime), Recreate strategy, grace and progress deadlines, process liveness, HTTP readiness and namespace-local Secret references. Apply [`Cluster installation.Namespace`](data-model.md#deployment), [`Cluster installation.stable selectors`](data-model.md#deployment), [`Cluster installation.Service name and port`](data-model.md#deployment), [`Cluster installation.existing Secret name`](data-model.md#deployment), [`Runtime configuration.Database destination`](data-model.md#deployment), [`Runtime configuration.authentication`](data-model.md#deployment), [`Runtime configuration.optional external secret`](data-model.md#deployment).
- [X] T023 [P] [US2] Create `deploy/helm/Chart.yaml` and `deploy/helm/values.yaml` with the full [values contract](contracts/deployment.md#kubernetes), including pull settings, application settings, extra environment entries, Service and resources. Use [`Chart.Name`](data-model.md#build-and-release), [`Chart.chart version`](data-model.md#build-and-release), [`Chart.app version`](data-model.md#build-and-release), [`Chart.default image`](data-model.md#build-and-release), [`Runtime configuration.nonsecret settings`](data-model.md#deployment).
- [X] T024 [P] [US2] Add `deploy/overlays/local/kustomization.yaml` for the example namespace, local image and pull policy without editing the base. Follow [`Cluster installation.image reference`](data-model.md#deployment).
- [X] T025 [P] [US2] Implement the default naming convention and reserved `custom-` prefix with JSON-pair hash suffix for overrides and long names. Preserve Helm ownership checks. Implement stable labels, image pin selection and environment validation in `deploy/helm/templates/_helpers.tpl` per the [naming rules](contracts/deployment.md#kubernetes) and [`Cluster installation.release or base identity`](data-model.md#deployment).
- [X] T026 [US2] Render the shared cluster contract in `deploy/helm/templates/deployment.yaml` and `deploy/helm/templates/service.yaml`. Quote namespaces and settings, honor overrides and emit the actual rollout command and Service address in `deploy/helm/templates/NOTES.txt`. Verify workload and selector parity with the base.
- [X] T027 [US2] Complete `README.md` and `deploy/helm/README.md` with checkout installs, local and published image selection, private pulls, digest pins, existing Secret setup, the [project and writable mount preflight](quickstart.md#compose-move), backup, stop-first switch, readiness, volatile state, upstream reconciliation and rollback. Run T015–T019 with the US1 candidate.

**Checkpoint** Each deployment can be installed, replaced and recovered using synthetic inputs. The database and external Secret outlive removal of the application.

## Phase 5 — US3 · Publish a consistent release (P1)

**Goal** Deliver the tested bytes only on eligible events and resume partial writes safely. Covers FR-001, FR-002, FR-003, FR-009, FR-011, FR-012, FR-013 and the release guidance in FR-015.

**Independent test** Run the [publication matrix](spec.md#publication-and-discovery) against a disposable registry and simulated GitHub API. Compare inventories, version output, all file hashes and digests before and after each run. Replay older main and interrupted tag runs. Verify catalog handoff eligibility locally. SC-003 and SC-004 apply.

### Tests

- [X] T028 [P] [US3] Table-test the [event rules](contracts/release.md#event-rules) in `internal/release/events_test.go`. Include forks, ordinary and catalog dispatch, branch lookalikes, deleted and moved refs, annotated tags, valid zero components, leading zeros, missing parts, suffixes and build metadata.
- [X] T029 [P] [US3] Test packaged chart metadata, image selection, conditional license, layer versus manifest hashes and executable and archive checksum failures in `internal/release/package_test.go`. Reject altered or mismatched staged identities, missing recovery inputs and secret-bearing bundles.
- [X] T030 [P] [US3] Model remote state with Go HTTP fixtures in `internal/release/publish_test.go`. Exercise absent, identical, conflicting and unreadable destinations, main advancing immediately before and during promotion, an older rerun after a newer promotion, post-write digest checks and next-run reconciliation. Simulate lost replies and interruptions after every write, including a published release with a failed catalog refresh.
- [X] T031 [P] [US3] Drive the command in `tests/release/publication_test.go` against a local registry and fake GitHub endpoints. Verify both image aliases, exact release file set and notes, literal OCI chart path using Helm, byte equality, stale reruns and unchanged inventories for failed pre-publication gates and ineligible events. Resume after each interrupted write and verify completed bytes remain unchanged. Simulate a failed Pages handoff and report only the pending catalog. Isolate credentials and client configuration.
- [X] T032 [P] [US3] Exercise workflow gating in `tests/release/workflow_test.go`. Check required validation dependencies, protected event paths, job permissions, immutable handoff, rerun identity and writer serialization. Ensure failed pre-publication checks block new image and release writes.

### Implementation

- [X] T033 [P] [US3] Implement event classification, strict numeric version parsing, trusted repository checks and tag dereferencing in `internal/release/events.go` using [`Release.Repository and immutable tag`](data-model.md#build-and-release), [`Release.commit`](data-model.md#build-and-release). Keep untrusted event data out of executable shell text.
- [X] T034 [P] [US3] Package the US2 chart once in `internal/release/package.go` with Helm and validate the archived chart, default image and conditional license. Prepare an ORAS layout with the [Helm media types](contracts/release.md#build-outputs) and feed the unchanged archive to T013 using [`Chart.archive filename`](data-model.md#build-and-release), [`Chart.archive SHA-256`](data-model.md#build-and-release), [`Chart.OCI manifest digest`](data-model.md#build-and-release), [`Release.chart`](data-model.md#build-and-release).
- [X] T035 [P] [US3] Write the operator impact for the tagged revision in `.github/release-notes.md`. Document the Compose move, configuration implications and effect on search eligibility, including unchanged behavior.
- [X] T036 [US3] Implement bundle preparation and verification in `internal/release/bundle.go`. Bind the checked artifacts and notes to [`Staged bundle.Original workflow run ID`](data-model.md#build-and-release), [`Staged bundle.ref`](data-model.md#build-and-release), [`Staged bundle.commit`](data-model.md#build-and-release), [`Staged bundle.expected file hashes`](data-model.md#build-and-release), [`Staged bundle.image and chart descriptors`](data-model.md#build-and-release), [`Staged bundle.release files and notes inputs`](data-model.md#build-and-release). Verify the external artifact ID and digest separately and refuse incomplete or changed recovery inputs.
- [X] T037 [US3] Implement [preflight and recovery](contracts/release.md#write-order-and-recovery) in `internal/release/reconcile.go`. Inspect live refs and all fixed destinations before writes. Re-read after uncertainty, skip exact matches, stop on conflicts and report completed, conflicting and outstanding destinations without secrets.
- [X] T038 [P] [US3] Implement digest-preserving ORAS transfers and post-write verification in `internal/release/registry.go`. Separate development and numbered releases. Skip stale promotions under the writer lock. Check the main tip immediately before promotion, verify the digest and reread the tip afterward. Report races for the next eligible run without rollback. Preserve [`Release.image index`](data-model.md#build-and-release).
- [X] T039 [P] [US3] Implement draft creation or resumption in `internal/release/github.go`. Combine generated notes and reviewed impact, verify title, target and downloaded attachments before publishing, then verify the result. Never replace existing assets. Apply [`Release.generated notes and operator impact`](data-model.md#build-and-release).
- [X] T040 [US3] Wire the operations into `internal/release/main.go` in [lifecycle order](data-model.md#publication-transitions). Require verified inputs and reconciliation on rerun. Expose a successful release result for catalog refresh and keep it distinct from main promotion and validation-only runs.
- [X] T041 [US3] Extend read-only jobs in `.github/workflows/ci.yml` to build once, transport the candidate without losing modes, run both native architecture checks on those exact files, validate Compose, base and overlay, lint and render source and packaged charts, and run `make test` and `make e2e`. Validate a fixture release on non-release events without publishing it.
- [X] T042 [US3] Wire trusted publishing jobs in `.github/workflows/ci.yml` behind all T041 gates. Retain the verified bundle for the rerun window, recover by original run ID and digest, separate package and release write scopes and serialize the entire write sequence without cancellation. Leave the catalog handoff for T051.
- [X] T043 [US3] Document tag behavior, immutable versions, promotion races and partial failure recovery in `README.md`. Run T028–T032 against disposable destinations and compare rerun inventories.
- [X] T044 [US3] Add the [repository-owner readiness checklist](plan.md#publication-readiness) to `README.md`. Cover branch and tag protections, runner access, registry and release permissions, Pages setup, artifact retention and first-publication visibility and pull checks for both GHCR packages.

**Checkpoint** Release assets and registry objects can be verified and recovered independently. Keep the workflow off publishing refs until US4 completes the catalog path.

## Phase 6 — US4 · Find and install an older chart (P2)

**Goal** Keep every verified chart discoverable and installable from OCI and the indexed repository. Covers FR-009, FR-011, FR-012, FR-014 and FR-015.

**Independent test** Seed two fixture releases, rebuild using only published fixture data, find and install each version through both channels and compare its three downloads. Corrupt one entry and prove the existing site remains usable. SC-003, SC-004 and SC-005 apply.

### Tests

- [X] T045 [P] [US4] Test first publication, pagination, ignored aliases, numeric ordering, prior version retention and incomplete, mislabeled or changed entries in `internal/release/catalog_test.go`. Assert errors identify the affected version and no incomplete site is promoted.
- [X] T046 [P] [US4] Publish local fixtures `1.2.9` and `1.2.10` in `tests/release/catalog_test.go`. Serve the unchanged site privately. Verify public URL resolution offline, keep indexed archive requests local, search and pull with Helm, and compare downloads across channels. Install both versions via both channels on isolated kind workloads with matching local images. Compare staged and promoted bytes.
- [X] T047 [P] [US4] Test release-triggered and trusted manual catalog refresh in `tests/release/pages_test.go`. Deny ordinary dispatch and untrusted refs. Test shared serialization and failed Pages recovery after publication. Require every catalog check and no registry or release write permission on manual rebuilds. Assert application, native, image and deployment jobs are skipped. Preserve the old site on failure.

### Implementation

- [X] T048 [P] [US4] Build the [verified catalog inventory](contracts/release.md#catalog) in `internal/release/catalog.go` from all registry pages, published releases and the prior index. Validate downloaded metadata, selected image, layer and release checksums, preserving bytes and sorting newest first by numeric version. Apply [`Catalog entry.Numeric version`](data-model.md#build-and-release), [`Catalog entry.chart name`](data-model.md#build-and-release), [`Catalog entry.archive URL and SHA-256`](data-model.md#build-and-release).
- [X] T049 [P] [US4] Create the landing page template in `.github/helm/index.html` with repository setup, search, chart guide, index, versioned release notes and direct archive links in descending numeric order.
- [X] T050 [US4] Add catalog generation to `internal/release/main.go` and `internal/release/site.go`. Write the verified archives, Helm index with relative archive filenames and rendered page into a fresh staging directory. Verify production URL resolution offline. Validate links, search, pulls and installs against the private site and hand off its exact files without regeneration.
- [X] T051 [US4] Connect the release result in `.github/workflows/ci.yml` to `.github/workflows/helm-pages.yml`. Run all [catalog checks](contracts/release.md#catalog) on both paths. For trusted manual dispatch from main, skip T041 builds and application suites and deny registry and release writes. Share T042 serialization without reacquiring the caller's lock. Restrict Pages and ID token grants to deployment and verify handoff hashes before promotion.
- [X] T052 [US4] Finish `deploy/helm/README.md` and `README.md` with exact OCI and indexed installation commands, version search, checksum comparison, Pages setup and independent catalog recovery. Run T045–T047 using only fixture URLs and the published steps.

**Checkpoint** Older installs remain reproducible. A catalog-only rerun requires no write access to GHCR or Releases.

## Phase 7 — Polish and cross-cutting checks

Confirm the complete path through all four stories before enabling publication.

- [X] T053 [P] Rehearse the operator guides in `README.md` and `deploy/helm/README.md` from clean environments. Fix missing steps or stale paths and distinguish migration of an existing Searcharr deployment from first-time setup. Check private pulls and rollback with matching data and key.
- [X] T054 [P] Audit distributed files and diagnostics in `tests/release/redaction_test.go` with synthetic canaries. Check image contents, chart archives, site, release files, workflow evidence and failure output. Cover unwanted private files and verify that a missing project license never borrows the reference's license.
- [X] T055 Verify the [publication readiness checklist](plan.md#publication-readiness) using available read-only evidence. Record confirmed, missing and unverifiable settings, outstanding owner actions before enablement and pending first-publication checks in `tests/release/acceptance.md`. Do not change settings or publish.
- [ ] T056 Run [the full quickstart](quickstart.md) on both native platforms, including the Go regression and end-to-end suites. Record redacted commands, tool versions, artifact hashes and per-story results alongside T055 in `tests/release/acceptance.md`. Confirm SC-001, SC-002, SC-003, SC-004 and SC-005 before marking complete.

## Dependencies and execution order

```mermaid
flowchart LR
    A["Setup · T001–T002"] --> B["Foundations · T003–T004"]
    B --> C["US1 · T005–T014"]
    C --> D["US2 · T015–T027"]
    C --> E["US3 · T028–T044"]
    D --> E
    E --> F["US4 · T045–T052"]
    F --> G["Final checks · T053–T056"]
```

- Finish setup and foundations before any story. Run each story's tests before its implementation and rerun them at the checkpoint.
- US1 uses a local chart fixture. US2 consumes its candidate image. US3 needs US1's verified files and US2's real chart and deployment checks.
- US4 consumes US3's release format and local publication fixtures. It can rebuild a catalog from existing fixtures without running a new release.
- T042 and T051 form one shipping change. Validate their integration before merging to a publishing ref. Complete all four checkpoints before T053–T056. Finish the parallel final checks before T055, then record acceptance in T056.

## Parallel execution

Within each row, start the listed tasks together after the prerequisite. Wait for the row to finish before moving to dependent work. All unmarked tasks run in ID order.

| Phase | Prerequisite | Independent tasks |
| --- | --- | --- |
| Setup | Existing checkout | T001, T002 |
| Foundations | Setup complete | T003, T004 |
| US1 tests | Foundations complete | T005, T006, T007 |
| US1 implementation | US1 tests written | T008, T009 |
| US2 tests | US1 complete | T015, T016, T017, T018, T019 |
| US2 implementation | US2 tests written | T020, T021, T022, T023 |
| US2 customization | T020–T023 complete | T024, T025 |
| US3 tests | US2 complete | T028, T029, T030, T031, T032 |
| US3 preparation | US3 tests written | T033, T034, T035 |
| US3 destinations | T037 complete | T038, T039 |
| US4 tests | US3 complete | T045, T046, T047 |
| US4 site | US4 tests written | T048, T049 |
| Final checks | US4 complete | T053, T054 |

Parallelism here concerns implementation work. Keep tests using a shared host port and real publication writes serialized.

## Implementation strategy

1. **MVP** Complete T001–T014 and demonstrate the verified binary and image on both architectures.
2. **Deployment** Complete US2 and rehearse a stop-first migration with a disposable copy of the old layout.
3. **Distribution** Complete US3 and US4 against local destinations. Exercise failed validation, partial writes, recovery and an older-version install.
4. **Acceptance** Finish the clean-environment checks. Review readiness before enabling publication and track first-publication checks separately from fixture results.
