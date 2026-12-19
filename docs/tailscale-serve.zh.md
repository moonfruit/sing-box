# Tailscale Serve

在 Tailscale 端点中设置 `serve`，即可使用节点的 Tailscale 域名向 tailnet 提供服务。每条规则选择一种监听模式：

- `http` 或 `https`：设置后端 URL `proxy`，并可选填挂载路径 `path`（默认 `/`）。
- `tcp` 或 `tls_terminated_tcp`：设置转发地址 `forward`。

后端须使用回环地址。Serve 沿用端点的拨号配置。例如，若 `detour` 指向远程 SOCKS 代理，`127.0.0.1` 指该代理的回环地址。原生 h2c 传输是个例外：通过 HTTP/2 收到的 gRPC 请求转发到明文 HTTP/2 后端时，连接使用节点本机的网络。HTTPS 和 TLS 终止需要节点 Tailscale 域名的证书。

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

节点就绪后，端点会将列出的规则应用到当前 Tailscale 配置档案中，保留其他端口和路径。省略 `serve` 或设为 `[]` 时，已保存的规则不变。若端口已被其他协议占用，须先解除冲突才能应用启动设置。

运行期间可通过 API 修改或删除规则，修改会保存在 `state_directory` 中。配置文件仍列出的规则会在下次端点启动时恢复。要永久下线此类服务，请从配置文件移除条目，并通过 API 删除已保存的规则。

```bash
sing-box api tailscale serve list --endpoint ts-ep
sing-box api tailscale serve set --endpoint ts-ep --https 443 --path /test http://127.0.0.1:8000
sing-box api tailscale serve remove --endpoint ts-ep 443 --path /test
```

删除时省略 `--path` 会删除整个端口及其所有 Web 路径。
