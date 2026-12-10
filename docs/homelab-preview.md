# Manual fork previews

1. In `mrledlabs/arrchitect`, open **Actions → Homelab preview → Run workflow**.
2. Leave **Use workflow from** on `main`. Select the feature branch in the
   **Feature branch to test and publish** field, then start the run.
3. Open the completed run's summary for the commit, image tag and chart version.

The workflow resolves the selected branch once. It tests that commit and
publishes a Linux `amd64`/`arm64` image and a Helm chart that uses its `sha-...`
image tag. It does not update moving image tags or run when a feature branch is
pushed. No workflow changes are needed on the feature branches.

For example, to install a Transmission preview, copy the chart version from the
run summary:

```sh
helm upgrade --install arrchitect oci://ghcr.io/mrledlabs/charts/arrchitect \
  --version '<chart version from the run summary>' \
  --namespace arrchitect --create-namespace --set apps.transmission=true
```

For NZBHydra2, use `--set apps.nzbhydra2=true` instead. If the packages are
private, log in to `ghcr.io` with Helm and set `imagePullSecrets` for the cluster.
The fork's Actions runs need write access to both GHCR packages.
