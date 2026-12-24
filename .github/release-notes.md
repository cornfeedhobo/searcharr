## Operator impact

Pull the image from `ghcr.io/cornfeedhobo/searcharr`. Install the chart from
`oci://ghcr.io/cornfeedhobo/searcharr/helm`, the
[Helm repository](https://cornfeedhobo.github.io/searcharr/) or the
`.tgz` attached to this release.

Built-in login stays enabled by default. Behind Authentik or another
[authenticating proxy](https://github.com/cornfeedhobo/searcharr#reverse-proxies),
set `AUTH_DISABLED=true` (Helm `config.AUTH_DISABLED=true`) and omit
`AUTH_PASSWORD`. Compose now checks the password at application startup.

To block direct access with login disabled, set `FORWARDED_ALLOW_TOKEN` and
have the proxy overwrite `X-Forwarded-Token` after login. Only health probes
are exempt, even for trusted proxy IPs. **If the token is unset or empty,
anyone who can reach Searcharr has full access.**

Database schema, application configuration defaults and search eligibility are
unchanged. Stop the previous scheduler before switching deployments. Review
upstream activity before retrying interrupted actions.
