## Operator impact

Pull the image from `ghcr.io/cornfeedhobo/searcharr`. Install the chart from
`oci://ghcr.io/cornfeedhobo/searcharr/helm`, the
[Helm repository](https://cornfeedhobo.github.io/searcharr/) or the
`.tgz` attached to this release.

The Compose files moved to `deploy/compose/`. Preserve the old project,
PostgreSQL volume and private environment. Follow the [move procedure](https://github.com/cornfeedhobo/searcharr#move-an-existing-compose-installation)
before startup. Kubernetes installs require an existing database and Secret.

Database schema, application configuration defaults and search eligibility are
unchanged. Stop the previous scheduler before switching deployments. Review
upstream activity before retrying interrupted actions.
