# Fork preview builds

The fork publishes preview operator images on pushes to `feature/change-reporting`,
`feature/hydra2`, and `feature/transmission` after tests pass. Each build publishes
an amd64/arm64 image at `ghcr.io/mrledlabs/arrchitect:sha-<full-commit>` and
updates the corresponding moving branch tag (`change-reporting`, `hydra2`, or
`transmission`). Use the commit tag or image digest for reproducible installs.

Download and unzip the `arrchitect-chart-sha-<full-commit>` artifact from the
matching **Homelab preview** Actions run. The chart already points at the
matching fork image and commit tag. For example:

```sh
helm upgrade --install arrchitect ./arrchitect-0.0.0-hydra2.123.1.tgz \
  --namespace arrchitect --create-namespace --set apps.nzbhydra2=true
```

Enable `apps.transmission=true` instead for the Transmission branch. If GHCR
keeps the package private, give the cluster a registry pull secret and set
`imagePullSecrets` in your Helm values. Fork Actions must be enabled, and the
package must allow this repository's Actions runs to write if it existed
before the workflow was installed.

The upstream tag-based release workflow is unchanged. Do not use upstream
release tags to publish fork previews.
