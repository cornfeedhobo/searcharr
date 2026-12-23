# Artifact identities and lifecycle

[Feature 002](spec.md) · [Deployment contract](contracts/deployment.md) · [Release contract](contracts/release.md)

These records describe files, registry objects, release metadata and deployment
inputs. Searcharr keeps its [existing application data model](../001-automate-media-search/data-model.md).
No new tables, migrations, services or operator credentials are needed for tracking releases.

## Build and release

| Record | Identity and fields | Invariants |
| --- | --- | --- |
| Build | Source repository, full commit, version, Linux architecture, executable SHA-256 | Exactly one executable for each of `amd64` and `arm64`. Each hash matches the corresponding image file. Local defaults are `dev` and `unknown`. |
| Image index | Repository, index digest, platform descriptors, version, source, revision, optional license | One runnable descriptor per supported platform. Both release tags refer to the same index digest. Additional attestations cannot substitute for platforms. |
| Chart | Name `searcharr`, chart version, app version, default image, archive filename, archive SHA-256, OCI manifest digest | Published versions agree. The indexed chart and OCI layer match the GitHub release checksum. Source defaults are `0.0.0` and `latest`. |
| Release | Repository and immutable tag, commit, image index, chart, two binaries, `SHA256SUMS`, generated notes and operator impact | The checksum file contains three distinct relative basenames. Exactly four attached files, excluding host-generated source links. No mutable development alias belongs to a release. |
| Staged bundle | Original workflow run ID, ref, commit, expected file hashes, image and chart descriptors, release files and notes inputs | One verified bundle per publishing run. Record the artifact ID and digest separately from its contents. No tokens or environment files. Only release tags need a chart and release files. |
| Catalog entry | Numeric version, chart name, archive URL and SHA-256 | One relative archive filename per version resolves to a stable public URL and to the same verified bytes in staging. A replacement catalog includes every prior published version and every newly verified version. |

`V` has three unsigned decimal components with no redundant leading zeros.
`v0.0.0` is a valid release tag. A checkout chart at version `0.0.0` is distinguished
by its `latest` app version. Compare versions numerically by component.

### Publication transitions

1. **Classified → validated** — Select the event lane by full ref and event type. Non-publishing runs end here. Invalid release tags and failed pre-publication checks end before external writes. A trusted manual catalog rebuild enters the indexing step directly with published artifacts.
2. **Validated → staged** — Freeze the tested outputs and record their identity. Reuse that identity on reruns.
3. **Staged → inspected** — Check the live ref and every fixed destination. An absent object can be created. An exact match is complete. Conflicting or unreadable objects stop the run.
4. **Inspected → published** — For development, verify the immutable commit image and apply the [serialized tip checks](contracts/release.md#write-order-and-recovery) before and after promoting its digest. For a release, verify the fixed images and chart, then publish the verified release. Check the result of each write.
5. **Published → indexed** — Rebuild and validate the entire chart catalog before replacing the previous site. A failed refresh leaves the old site and completed release intact. Report the catalog as outstanding and retry only the refresh.
6. **Interrupted → inspected** — Report observed and pending destinations. Retain each completed immutable destination. Use the original bundle and re-read state, including any write with an unknown result. A mismatch requires investigation. Never replace fixed content or delete a partial release to make a retry pass.

## Deployment

| Record | Fields | Validation and lifetime |
| --- | --- | --- |
| Compose installation | Project name, service names, database mount name and destination, private environment source | The project and effective writable mount must match the running installation before a move. Check the source, volume name, type and destination. Keep `db` and its data independent of app replacement. |
| Cluster installation | Namespace, release or base identity, stable selectors, image reference, Service name and port, existing Secret name | One scheduler per database. Secret and database survive package removal. The Service selects only the matching installation. |
| Runtime configuration | Database destination, authentication, optional external secret, nonsecret settings | Distribute references only. Preserve external secret identity through restart and recovery. Never include its value in build or test evidence. |

**Lifecycle** Provisioned → starting → ready → draining → stopped. A query outage
can move a running process from ready to unready and back. Lost database ownership
requires exit. Replacement begins after shutdown. Changing deployment method
retains committed state and resets the [documented in-memory state](../../README.md#availability-and-recovery).
