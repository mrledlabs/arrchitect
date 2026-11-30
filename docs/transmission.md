# Transmission

Enable `apps.transmission=true` with the Transmission preview chart. Apply the
[sample manifest](../config/samples/transmission.yaml) after adjusting the URL
and Secret references. The sample starts in observe mode. Inspect
`kubectl get transmission -n media -o yaml` and switch to `enforce` when ready.

The controller uses the standard `/transmission/rpc` endpoint. Set the URL to
include the `/transmission` prefix or your configured prefix, without `/rpc`.
It supports legacy RPC and the JSON-RPC 2.0 protocol announced by Transmission
4.1 and later. It manages only declared session settings, such as directories,
queues and speed or ratio limits. It does not manage individual torrents, the
container, or `settings.json`.

For LinuxServer's image, set `USER` and `PASS` on the container and reference
matching keys in a Kubernetes Secret. Omit both references only when RPC
already accepts unauthenticated requests. If `HOST_WHITELIST` or `WHITELIST`
is configured, allow the Service host and the operator's source address as
appropriate. Keep the RPC interface private or serve it over trusted HTTPS.
Settings set by LinuxServer environment variables at startup remain the
container's responsibility. Paths are inside the Transmission container.
