# Manual fork previews

1. In `mrledlabs/arrchitect`, open **Actions → Homelab preview → Run workflow**.
2. Leave **Use workflow from** on `main`. Select the branch in the
   **Branch to test and publish** field, then start the run.
3. Open the completed run's summary for the commit, image tags and chart version.

The workflow resolves the selected branch once. It tests that commit and
publishes Linux `amd64`/`arm64` operator and CLI images, both tagged `sha-...`.
The Helm chart uses the matching operator image. The workflow does not update
moving image tags or run on branch pushes.

To try a CLI change such as `fix/export-indexer-credentials`, select that branch
and substitute the CLI image from the run summary for the upstream image in
your [in-cluster export command](export.md). The operator and Helm chart do not
need to be upgraded to test the CLI.

For example, to install a Transmission preview, copy the chart version from the
run summary:

```sh
helm upgrade --install arrchitect oci://ghcr.io/mrledlabs/charts/arrchitect \
  --version '<chart version from the run summary>' \
  --namespace arrchitect --create-namespace --set apps.transmission=true
```

For NZBHydra2, use `--set apps.nzbhydra2=true` instead. If the packages are
private, log in to `ghcr.io` with Helm and set `imagePullSecrets` for the cluster.
The fork's Actions runs need write access to the GHCR packages.
