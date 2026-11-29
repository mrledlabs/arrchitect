# NZBHydra2 on the local branch

The `NZBHydra2` resource configures an existing NZBHydra2 instance. It creates
and updates Newznab and Torznab indexers by name and sets selected global
search options. It never removes indexers, even when the resource is deleted.
Omitted settings and indexers are left alone. To point an existing indexer at a
different host or change its search module, use a new name and remove the old
entry manually.

The integration uses the internal admin config API and was checked against
NZBHydra2 9.3.4. It supports HTTP Basic with an admin account and instances
whose config is already accessible without authentication. It does not support
form login, OIDC, or using NZBHydra2's Newznab API key for admin access.
Leave CSRF protection on. Include the URL base in `spec.connection.url` if
set, and prefer HTTPS when sending credentials across an untrusted network.

## Install and configure

Build the operator image from this branch. For a local kind cluster named `kind`:

```sh
make docker-build IMG=arrchitect:hydra2
kind load docker-image arrchitect:hydra2 --name kind
helm upgrade --install arrchitect ./chart/arrchitect \
  --namespace arrchitect --create-namespace \
  --set image.repository=arrchitect --set image.tag=hydra2 \
  --set image.pullPolicy=IfNotPresent --set apps.nzbhydra2=true
```

Copy [`config/samples/nzbhydra2.yaml`](../config/samples/nzbhydra2.yaml) and
replace the URL and indexer details. Create the referenced Secrets in the same
namespace. If adopting an indexer whose API key is already in NZBHydra2, omit
`apiKeySecretRef` to leave that key in place. Use one resource per NZBHydra2
instance. Avoid saving the admin form during reconciliation because NZBHydra2
requires a whole-config save and offers no conditional write.

The sample starts in observe mode. Run `kubectl describe nzbhydra2 -n media`
to see drift, then change `spec.reconcile.driftPolicy` to `enforce` when ready.
Confirm new indexer capabilities in the NZBHydra2 UI if needed.

The branch's CLI can export the supported fields with `arrchitect export
nzbhydra2 --url URL`. Set `ARRCHITECT_USERNAME` and `ARRCHITECT_PASSWORD` for
HTTP Basic. Use `--secret-file` to keep credentials out of the manifest.
Masked indexer keys appear as unfilled Secret keys; fill them before applying,
or remove the matching references to keep keys on the existing instance.
