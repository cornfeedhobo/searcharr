<!-- Sync impact
Initial template → 1.0.0. Adopt five principles, operating constraints, review, and governance.
No removals or deferred amendments.
-->
# Searcharr Constitution

## Core Principles

### I. Preserve observable behavior

Changes to selection, timing, search outcomes or operator actions MUST include an example
with the expected decision. Record deliberate differences from the reference in the plan.

### II. Keep the operator in control

Only explicit operator actions may import or discard files. Dry runs MUST never grab.
A stale target or an inconclusive safety check MUST prevent the affected action.
Distinguish refusal from an unknown result before considering a retry.

### III. Keep credentials private

Authenticate management access, mask secrets, reject cross-origin writes and never
forward credentials across redirects. Tests MUST cover the error paths too.

### IV. Protect progress

Use PostgreSQL as the sole durable store. Changes that belong together MUST commit
together. An upstream request and a local write can fail independently. Document and
test recovery without blindly repeating the upstream action.

### V. Prove behavior offline

Every change to an external action MUST have a repeatable test against a simulated
Sonarr or Radarr. Verify persistence against real PostgreSQL. Use synthetic data only.

## Operating constraints

Ship one Go service. Sonarr and Radarr own media, queues and indexer access.
Searcharr MUST work without mounting downloads or the media library.

## Review and validation

Review each change against its story, contracts and failure cases. Schema changes
require a versioned migration and a recovery procedure. A release must document
configuration changes and any effect on search eligibility.

## Governance

These principles apply to every feature. Amend them in a reviewed change with the
reason, impact on existing specs and transition steps. Increment the major version
for incompatible changes, minor for new obligations, patch for clarifications.

**Version** 1.0.0 | **Ratified** 2026-12-22 | **Last Amended** 2026-12-22
