# Tailscale Serve（reF1nd 扩展）

通用端点字段请参阅[上游 Tailscale 端点文档](https://sing-box.sagernet.org/zh/configuration/endpoint/tailscale/)。

`serve` 在当前节点上向 tailnet 提供服务。每条规则选择一种模式：

- `http` 或 `https`：指定监听端口、回环后端 URL `proxy`，以及可选的挂载路径 `path`（默认 `/`）。
- `tcp` 或 `tls_terminated_tcp`：指定监听端口和回环转发地址 `forward`（`host:port`）。

```json
"serve": [
  { "https": 443, "path": "/app", "proxy": "http://127.0.0.1:3000" },
  { "https": 443, "path": "/metrics", "proxy": "http://127.0.0.1:9090" },
  { "tcp": 2222, "forward": "127.0.0.1:22" }
]
```

HTTPS 和 TLS 终止需要节点 Tailscale 域名的证书。后端连接沿用端点的拨号配置：如果 `detour` 指向远程 SOCKS 代理，`127.0.0.1` 指的是代理服务器的回环地址。例外是通过 HTTP/2 收到并转发到明文 HTTP/2（h2c）后端的 gRPC 请求，这类连接使用节点本机的网络。

节点上线后，端点将声明的规则应用到当前节点配置，保留其他 Serve 端口及路径。省略 `serve` 或设为空数组时，已保存的规则保持不变。如果已有端口的协议不兼容，本次启动不会应用整批声明规则。请在下次启动前解除冲突，或释放端口后直接通过 API 设置规则。

```bash
sing-box api tailscale serve list --endpoint ts-ep
sing-box api tailscale serve set --endpoint ts-ep --https 443 --path /test http://127.0.0.1:8000
sing-box api tailscale serve remove --endpoint ts-ep 443 --path /test
```

删除时省略 `--path` 会删除整个端口。运行时修改保存在 `state_directory` 下；配置文件中声明的规则会在下次端点启动时恢复。要永久删除规则，请从配置文件移除条目，再通过 API 删除已保存的规则。

在 `sing-tailscale` 后端上，Serve 使用自己的规则存储，不导入原生 `tailscaled` 的 Serve 和 Funnel 配置。需要保留的旧规则请重新声明。此功能不会创建公开的 Funnel 监听器。
