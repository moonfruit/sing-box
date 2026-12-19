# Tailscale Serve

Set `serve` on a Tailscale endpoint to publish services to the tailnet using the node's Tailscale name. Each rule selects one listening mode:

- `http` or `https`: set a backend `proxy` URL and optionally a mount `path` (default `/`).
- `tcp` or `tls_terminated_tcp`: set a `forward` address.

Use a loopback address for the backend. Serve follows the endpoint's dial settings. For example, with a remote SOCKS detour, `127.0.0.1` refers to the SOCKS server's loopback address. The native h2c transport is an exception: gRPC requests received over HTTP/2 and forwarded to a cleartext HTTP/2 backend use the node's local network. HTTPS and TLS termination require a certificate for the node's Tailscale name.

```json
{
  "type": "tailscale",
  "tag": "ts-ep",
  "serve": [
    { "https": 443, "path": "/app", "proxy": "http://127.0.0.1:3000" },
    { "https": 443, "path": "/metrics", "proxy": "http://127.0.0.1:9090" },
    { "tcp": 2222, "forward": "127.0.0.1:22" }
  ]
}
```

After the node is ready, the endpoint applies the listed entries to the current Tailscale profile. Other paths and ports are preserved. An empty or omitted list leaves the stored rules intact. A port with a conflicting protocol must be freed before the startup settings can be applied.

The API can change or remove rules at runtime. Changes persist in `state_directory`. A rule still listed in the configuration is restored on the next endpoint startup. To remove it permanently, remove it from the configuration and delete the stored rule via the API.

```bash
sing-box api tailscale serve list --endpoint ts-ep
sing-box api tailscale serve set --endpoint ts-ep --https 443 --path /test http://127.0.0.1:8000
sing-box api tailscale serve remove --endpoint ts-ep 443 --path /test
```

Omitting `--path` on removal deletes the entire port, including all its web paths.
