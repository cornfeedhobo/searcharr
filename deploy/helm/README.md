# Searcharr on Kubernetes

Use one release per PostgreSQL 17 database. The database and credentials
belong to the operator. Create the namespace first. Prepare a private file
containing one unquoted `KEY=value` per line for `DATABASE_URL` and `AUTH_PASSWORD`.
Optional keys are `SECRET_KEY` and [`FORWARDED_ALLOW_TOKEN`](../../README.md#reverse-proxies).
Keep the file outside the checkout. Back up `SECRET_KEY` separately.

If Authentik protects every route, use `--set config.AUTH_DISABLED=true` and
omit `AUTH_PASSWORD`. To block direct requests, put `FORWARDED_ALLOW_TOKEN` in
the existing Secret and have the proxy overwrite `X-Forwarded-Token` with that
value after login. If the key is missing or empty, anyone who can reach the
Service or pod has full access.

```sh
kubectl -n media create secret generic searcharr --from-env-file=/private/searcharr.env
helm upgrade --install searcharr deploy/helm -n media --wait --timeout 16m
kubectl -n media rollout status deployment/searcharr --timeout=16m
kubectl -n media port-forward svc/searcharr 8000:8000
```

Check `curl -fsS http://127.0.0.1:8000/api/health` separately and sign in.
The default internal address is `http://searcharr.media.svc:8000`.
A checkout tracks `latest`. Keep overrides in a private values file.
Use `existingSecret` to select a different Secret. Use `config` for the
[nonsecret settings](../../README.md#run-from-source) and `extraEnv` for
additional entries. The default name is `searcharr-<release>` or `searcharr`
for release `searcharr`. Overrides use a reserved `custom-` prefix and an eight-digit hexadecimal suffix.

## Install a published version

The numeric chart version selects the matching image tag at
`ghcr.io/cornfeedhobo/searcharr`. Use the same namespace and Secret as above.
For a private chart, run `helm registry login ghcr.io` before installing.

```sh
V=1.2.3
helm upgrade --install searcharr oci://ghcr.io/cornfeedhobo/searcharr/helm \
  --version "$V" -n media --wait --timeout 16m
```

You can also search and install from the indexed repository.

```sh
V=1.2.3
helm repo add searcharr https://cornfeedhobo.github.io/searcharr/
helm repo update searcharr
helm search repo searcharr/searcharr --versions
helm upgrade --install searcharr searcharr/searcharr --version "$V" \
  -n media --wait --timeout 16m
```

To install the release tarball directly, download it into a clean directory
and verify the checksum before installing.

```sh
set -eu
V=1.2.3
gh release download "v$V" -R cornfeedhobo/searcharr -p SHA256SUMS -p "searcharr-$V.tgz"
test "$(sha256sum "searcharr-$V.tgz")" = "$(tail -n 1 SHA256SUMS)"
helm upgrade --install searcharr "./searcharr-$V.tgz" -n media --wait --timeout 16m
```

To compare all three downloads, use the verified tarball and indexed repository
from the steps above. Helm may name the OCI download after the repository.

```sh
mkdir oci indexed
helm pull oci://ghcr.io/cornfeedhobo/searcharr/helm --version "$V" -d oci
helm pull searcharr/searcharr --version "$V" -d indexed
cmp "searcharr-$V.tgz" oci/*.tgz
cmp "searcharr-$V.tgz" indexed/*.tgz
```

## Images

For a local image, load `searcharr:local` on every node and add
`--set image.repository=searcharr,image.tag=local,image.pullPolicy=Never`.
To pin a digest, set `image.repository` to the complete reference including
`@sha256:` and all 64 hex digits. A pin takes precedence over `image.tag`.
For a private registry, provision a pull Secret in the same namespace and
pass `--set 'imagePullSecrets[0].name=ghcr'`.

## Replacement and recovery

Back up PostgreSQL and the matching key before an upgrade. Recreate stops
the old pod first. When switching methods, stop the prior owner and wait for
shutdown before installing. Verify readiness, connections and progress.
`helm uninstall searcharr -n media --wait --timeout 16m` preserves the Secret
and database. Roll back with `helm rollback searcharr REVISION -n media --wait --timeout 16m`
only with compatible data and its key. Otherwise stop the workload, restore
a verified backup into an empty database and switch the Secret before
starting the matching version. Reconcile upstream commands before retrying.
