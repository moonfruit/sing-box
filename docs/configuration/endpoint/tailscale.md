# Tailscale Serve (reF1nd)

For the common endpoint fields, see the [upstream Tailscale endpoint documentation](https://sing-box.sagernet.org/configuration/endpoint/tailscale/).

`serve` publishes services to the tailnet on this node. Each rule chooses one mode:

- `http` or `https`: a listening port, a loopback `proxy` URL, and an optional mount `path` (default `/`).
- `tcp` or `tls_terminated_tcp`: a listening port and a loopback `forward` address (`host:port`).

```json
"serve": [
  { "https": 443, "path": "/app", "proxy": "http://127.0.0.1:3000" },
  { "https": 443, "path": "/metrics", "proxy": "http://127.0.0.1:9090" },
  { "tcp": 2222, "forward": "127.0.0.1:22" }
]
```

HTTPS and TLS termination require a certificate for the node's Tailscale name. The endpoint dials the backend using its dial settings: with a remote SOCKS detour, `127.0.0.1` refers to the SOCKS server. The exception is an HTTP/2 gRPC request proxied to a cleartext HTTP/2 backend (h2c), which uses the node's local network.

Once the node is online, the endpoint applies the declared rules to the current node profile and preserves all other Serve ports and paths. An omitted or empty list leaves stored rules intact. An incompatible protocol on an existing port prevents the startup batch from being applied. Resolve the conflict before the next startup, or use the API to set the rule directly after freeing the port.

```bash
sing-box api tailscale serve list --endpoint ts-ep
sing-box api tailscale serve set --endpoint ts-ep --https 443 --path /test http://127.0.0.1:8000
sing-box api tailscale serve remove --endpoint ts-ep 443 --path /test
```

Omitting `--path` on removal deletes the whole port. Runtime changes are saved under `state_directory`; declared rules are restored on the next endpoint startup. To remove a rule permanently, remove it from the configuration file and delete it through the API.

On the `sing-tailscale` backend, Serve has its own rule store. Native `tailscaled` Serve and Funnel configuration is not imported; redeclare any old rules you want to keep. No public Funnel listener is created.
