# Build, publication and catalog contract

[Feature 002](../spec.md) · Stories 1, 3 and 4 · [Artifact lifecycle](../data-model.md)

## Build outputs

`make build` generates the UI on the build host and produces `bin/searcharr`.
Use `VERSION=dev` and `REVISION=unknown` by default, stamping `main.version`
and `main.commit` in the service only. Accept the same arguments in the Dockerfile.
Apply `TARGETOS` and `TARGETARCH` only to the final static Go build with
`CGO_ENABLED=0`, `-trimpath` and `-tags timetzdata`. Keep the scratch runtime,
CA roots, browser assets and notices. Use the following OCI image labels under
`org.opencontainers.image` on both platforms.

| Key | Expected value |
| --- | --- |
| `title` | `Searcharr` |
| `source` | `https://github.com/cornfeedhobo/searcharr` |
| `version`, `revision` | Same inputs as [the executable](deployment.md#process-and-probes) |
| `licenses` | `MIT`. Include the repository's `LICENSE` in both the image and packaged chart. |

Export one multi-platform OCI layout and both platform filesystems from the
same Buildx solve. Preserve the index and extract `searcharr` from each platform
directory. Require Linux AMD64 and ARM64. Compare executable hashes with files
read independently from the corresponding images. Verify ELF machine type,
offline version output and startup on each native architecture before publication.

For `V=1.2.3` the release `Searcharr v1.2.3` has exactly these attachments.

| File | Validation |
| --- | --- |
| `searcharr-1.2.3-linux-amd64` | AMD64 binary |
| `searcharr-1.2.3-linux-arm64` | ARM64 binary |
| `searcharr-1.2.3.tgz` | Package `deploy/helm` once with both `--version 1.2.3` and `--app-version 1.2.3`. Render the archive and check the default image ends in `/docker:1.2.3` at the canonical repository. |
| `SHA256SUMS` | Three SHA-256 lines, one per preceding basename. Reject directories, duplicates, omissions, unexpected names and digest failures. Verify in a clean directory before upload and after download. |

Preserve source chart defaults. Create a local OCI chart layout with ORAS,
using the packaged chart metadata as `application/vnd.cncf.helm.config.v1+json`
and one unchanged archive as `application/vnd.cncf.helm.chart.content.v1.tar+gzip`.
Copy the manifest by digest to `ghcr.io/cornfeedhobo/searcharr/helm:1.2.3`.
The operator installs `oci://ghcr.io/cornfeedhobo/searcharr/helm --version 1.2.3`.
Do not append the chart name. Compare the content layer SHA-256 to the archive
checksum and exercise the exact URI with Helm before enabling publication.

## Event rules

Only trusted events on `cornfeedhobo/searcharr` can publish. Classify the event
and full ref before granting write permissions. Treat all inputs as data. For
release tags match `^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`.
Dereference annotated tags to their source commit. A deleted ref never publishes.

| Event after successful validation | Allowed writes |
| --- | --- |
| Push to `refs/heads/main` | Publish `ghcr.io/cornfeedhobo/searcharr/docker:sha-<full-commit>`, stamped `dev`. Promote its digest to `latest` under the serialized tip checks below. |
| Creation of valid `refs/tags/vV` | Publish image tags `vV` and `V` at one index digest, OCI chart `V`, [GitHub release](https://github.com/cornfeedhobo/searcharr/releases) and refreshed catalog. Never write the image alias `latest`. |
| Dedicated catalog dispatch from trusted main | Rebuild Pages from verified releases only. |
| All other events | No writes. Reject malformed `v` tags and moved release tags. A branch called `v1.2.3`, ordinary dispatch, fork or pull request has no publication rights. |

## Write order and recovery

For a dedicated manual catalog rebuild, use the [catalog checks](#catalog)
and the same writer lock as automatic refreshes. Skip the build, registry
publication and release creation steps. For new images and releases, follow
this sequence.

1. Run the full [validation suite](../quickstart.md) in read-only jobs.
   Stop on any failed gate before modifying a published destination. Stage
   the tested layouts and release files using the original run ID, commit and
   artifact digest. Retain the immutable bundle for at least the 30-day rerun
   window. Preserve generated notes and the maintainer's configuration and
   search eligibility impact statement, including explicit unchanged outcomes.
2. Serialize writers across publishing and catalog workflows in one repository
   concurrency group with queued runs and no cancellation. Hold the group for
   the entire write sequence. Grant package write only for registry publication,
   contents write only for release creation, and Pages and ID token write only
   to the deploy job. Keep all write credentials out of untrusted workflows.
3. Recheck live refs and inspect all fixed targets before the first write.
   Compare index and chart manifest digests, release source, notes and files.
   Skip exact matches. Fail closed on conflicts or indeterminate reads.
4. Copy missing OCI objects by digest and verify tags after each write.
   For main, re-read the tip immediately before promoting `latest`. Skip stale
   promotions even on rerun. Verify the alias digest and read the tip again
   after the write. Git refs and registry writes cannot be updated atomically.
   If the tip advanced, report the change and let the next eligible validated
   main run reconcile the alias. Never promote unvalidated bytes or roll back
   a newer successful promotion.
   For a release, create or resume its matching draft. Download and verify
   all four files, then publish the draft with generated notes and operator
   impact. Do not overwrite assets or move tags. Use a new version for changes.
5. Reconcile uncertain writes by reading destinations again. Report complete,
   conflicting and outstanding objects separately. Resume with the original
   verified bundle. If it expired after partial publication, require recovery
   of the same bytes and recorded digests. Never rebuild and assume equivalence.
   If Pages fails after the release is published, report the catalog as pending,
   keep the release and prior site intact and retry by dedicated catalog dispatch.

## Catalog

Automatic refresh and trusted manual rebuild share every check below. Manual
rebuild reads published data only. Skip application regression, executable
checks, image builds and the deployment package suite. Grant no registry or
release write access. Only the Pages deployment job may publish the site.

List all pages of OCI chart tags and published releases. Ignore nonnumeric
registry aliases. Require the union of prior indexed versions, canonical numeric
tags and released versions to have complete, matching records. A pending or
missing counterpart blocks replacement and identifies the version. Bootstrap
an empty history only for a confirmed first publication. Fail on read errors.

For every version verify chart name `searcharr`, chart and app versions,
rendered image, layer hash, release archive and checksum. Preserve the archive
bytes as `searcharr-V.tgz`. Put each archive beside `index.yaml` and use the
relative filename for both its index URL and its landing page download link.
For example, `urls: [searcharr-1.2.3.tgz]` resolves under the repository root
`https://cornfeedhobo.github.io/searcharr/` in production. Include repository
setup, search commands, chart guide, index and release notes on the page.
Sort numerically newest first.

Serve the unchanged candidate privately. Verify that resolving each archive URL
against the public index gives the advertised download location without fetching
it. Run Helm search, download and installation checks against the private site.
Confirm that all indexed archive requests stay on that site. Reject missing,
absolute or escaping archive links. Deploy the exact tested index, page and
archives without regeneration. Compare their hashes at handoff. Retain the
previous site on validation failure.

The release guide must cover initial GHCR package visibility and access for both
repositories, Pages setup, private pulls, verification before executable install,
supported architectures, tag behavior and the recovery procedure above.
