#!/usr/bin/env python3
"""Run against a Linux sing-box binary built with with_tailscale,with_gvisor.

Usage: run.py /path/to/sing-box [--system-interface]
The two nodes, control server and detour run in a private Docker network.
Only the compiler downloads dependencies. The runtime publishes no ports.
"""

import argparse
import json
import subprocess
import tempfile
import time
import uuid
from pathlib import Path


TOOLS = "golang:1.26-bookworm"
PEER = "tailscale/tailscale:v1.104.7"
HOST = "server.serve.test"
FIRST = "http://127.0.0.1:9501"
SECOND = "http://127.0.0.1:9502"
TCP = "127.0.0.1:9501"


def docker(*args, timeout=45, check=True):
    result = subprocess.run(["docker", *map(str, args)], capture_output=True,
                            text=True, timeout=timeout)
    if check and result.returncode:
        raise RuntimeError(result.stderr.strip() or result.stdout.strip())
    return result


def wait_for(operation, description, timeout=60):
    deadline = time.monotonic() + timeout
    last = ""
    while time.monotonic() < deadline:
        try:
            result = operation()
            if result:
                return result
        except (RuntimeError, ValueError) as error:
            last = str(error)
        time.sleep(0.4)
    raise RuntimeError(f"timed out waiting for {description}: {last}")


def build_control(directory):
    source = Path(__file__).resolve().with_name("control.go")
    docker("run", "--rm", "-v", f"{source}:/control.go:ro", "-v", f"{directory}:/out",
           "-e", "GOTOOLCHAIN=local", "-e", "CGO_ENABLED=0", TOOLS, "sh", "-ec",
           "cd /tmp && mkdir control && cd control && go mod init control && "
           "go mod edit -require=tailscale.com@v1.98.5 && "
           "go build -mod=mod -o /out/control /control.go", timeout=600)
    return directory / "control"


def credentials(directory):
    certs = directory / "state" / "certs"
    certs.mkdir(parents=True)
    # The native certificate store checks both the chain and the DNS name.
    # Keep ACME offline by seeding a fresh, trusted leaf for this synthetic node.
    docker("run", "--rm", "--network", "none", "-v", f"{directory}:/data",
           "-w", "/data", TOOLS, "sh", "-ec", """
openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj /CN=ServeFixtureCA \
    -keyout /tmp/ca.key -out ca.pem
openssl req -new -newkey rsa:2048 -nodes -subj /CN=server.serve.test \
    -keyout state/certs/server.serve.test.key -out /tmp/leaf.csr
echo 'subjectAltName=DNS:server.serve.test' >/tmp/ext
openssl x509 -req -in /tmp/leaf.csr -CA ca.pem -CAkey /tmp/ca.key -set_serial 1 \
    -days 2 -extfile /tmp/ext -out state/certs/server.serve.test.crt
""")


def exercise(directory, binary, control, system):
    network = "serve-test-" + uuid.uuid4().hex[:10]
    containers = []
    docker("network", "create", "--internal", network)

    def run(name, image, command, options=(), net=network):
        name = f"{network}-{name}"
        docker("run", "-d", "--name", name, "--network", net, *options, image, *command)
        containers.append(name)
        return name

    def ip(name):
        return docker("inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}",
                      name).stdout.strip()

    def config(name, value):
        (directory / name).write_text(json.dumps(value))

    try:
        ctrl = run("control", TOOLS, ["/control"], ["-v", f"{control}:/control:ro"])
        control_ip = ip(ctrl)
        url = "http://" + control_ip
        mounts = ["-v", f"{binary}:/sing-box:ro", "-v", f"{directory}:/data:ro"]
        config("socks.json", {
            "inbounds": [{"type": "socks", "listen": "0.0.0.0", "listen_port": 1080}],
            "outbounds": [{"type": "direct", "tag": "direct"}],
        })
        socks = run("socks", TOOLS, ["sh", "-ec", """
/fixture backend 9501 &
/fixture backend 9502 &
exec /sing-box run -c /data/socks.json
"""], [*mounts, "-v", f"{control}:/fixture:ro"])
        peer = run("peer", PEER, ["--tun=userspace-networking", "--socks5-server=127.0.0.1:1055",
                                  "--state=mem:"], ["--entrypoint", "tailscaled", "-e", "TS_NO_LOGS_NO_SUPPORT=true"])
        docker("exec", peer, "tailscale", "up", "--login-server", url, "--auth-key", "test-only",
               "--hostname", "client", "--accept-dns=false", "--timeout", "30s")
        probe = run("probe", TOOLS, ["sleep", "600"], ["-v", f"{directory}/ca.pem:/ca.pem:ro"],
                    net="container:" + peer)

        endpoint = {
            "type": "tailscale", "tag": "ts", "hostname": "server", "control_url": url,
            "auth_key": "test-only", "state_directory": "/state", "detour": "underlay",
            "system_interface": system, "serve": [{"http": 8080, "path": "/base/", "proxy": FIRST}],
        }
        settings = {
            "log": {"level": "debug"},
            "endpoints": [endpoint],
            "outbounds": [{"type": "socks", "tag": "underlay", "server": ip(socks), "server_port": 1080}],
            "services": [{"type": "api", "listen": "127.0.0.1", "listen_port": 9980}],
            "route": {"rules": [{"inbound": "ts", "action": "reject"}]},
        }
        config("server.json", settings)
        opts = [*mounts, "-v", f"{control}:/fixture:ro", "-v", f"{directory}/state:/state",
                "--entrypoint", "sh", "-e", "BOX_API_URL=http://127.0.0.1:9980",
                "-e", "SSL_CERT_FILE=/data/ca.pem", "-e", "TS_CERT_SHARE_MODE=ro",
                "-e", "TS_NO_LOGS_NO_SUPPORT=true"]
        if system:
            # Docker's internal bridge blocks external forwarding and omits the
            # default route. Give the interface monitor an underlay to select.
            gateway = docker("network", "inspect", "-f", "{{(index .IPAM.Config 0).Gateway}}",
                             network).stdout.strip()
            opts.extend(["--device", "/dev/net/tun", "--cap-add", "NET_ADMIN", "-e", f"GW={gateway}"])
        server = run("server", PEER, ["-ec", """
if [ -n "${GW:-}" ]; then ip route replace default via "$GW"; fi
/fixture backend 9503 &
exec /sing-box run -c /data/server.json
"""], opts)

        def api(*args, check=True):
            return docker("exec", server, "/sing-box", "api", "tailscale", "serve",
                          "--endpoint", "ts", *args, check=check)

        def peer_ip():
            peers = json.loads(docker("exec", peer, "tailscale", "status", "--json").stdout)["Peer"]
            return next((p["TailscaleIPs"][0] for p in (peers or {}).values()
                         if p["DNSName"].rstrip(".") == HOST), None)

        addr = wait_for(peer_ip, "server registration")

        def request(port, path, tls=False, *curl_args):
            scheme = "https" if tls else "http"
            return docker("exec", probe, "curl", "--silent", "--show-error",
                          "--max-time", "5", "--noproxy", "", "--socks5", "127.0.0.1:1055",
                          "--resolve", f"{HOST}:{port}:{addr}", "--cacert", "/ca.pem",
                          *curl_args, f"{scheme}://{HOST}:{port}/{path}", check=False)

        def fetch(port, path, token, tls=False, grpc=False):
            flags = ["--http2", "-H", "content-type: application/grpc", "-X", "POST"] if grpc else []
            result = request(port, path, tls, "--fail", *flags)
            if result.returncode:
                raise RuntimeError(result.stderr.strip())
            expected = ("HTTP/2.0 " if grpc else "HTTP/1.1 ") + {"first": "9501", "second": "9502", "local": "9503"}[token]
            if result.stdout != expected:
                raise RuntimeError(f"unexpected response on {port}/{path}: {result.stdout!r}")
            return True

        def listed(*parts):
            return any(row.split()[:len(parts)] == list(parts) for row in api("list").stdout.splitlines())

        wait_for(lambda: fetch(8080, "base/token", "first"), "configured HTTP")
        api("set", "--http", "8080", "--path", "/extra/", SECOND)
        api("set", "--tcp", "9901", TCP)
        api("set", "--https", "8443", FIRST)
        api("set", "--tls-terminated-tcp", "9443", TCP)
        for port, path, token, tls in [(8080, "extra/token", "second", False),
                                       (9901, "token", "first", False), (8443, "token", "first", True),
                                       (9443, "token", "first", True)]:
            fetch(port, path, token, tls)
        # The native h2c transport dials the node-local loopback.
        api("set", "--https", "8443", "--path", "/grpc/", "http://127.0.0.1:9503")
        fetch(8443, "grpc/token", "local", tls=True, grpc=True)
        assert listed("http", "8080", "/base/", FIRST)
        assert listed("http", "8080", "/extra/", SECOND)
        assert api("set", "--tcp", "8080", TCP, check=False).returncode != 0
        fetch(8080, "base/token", "first")
        detour_log = docker("logs", socks)
        for target in (f"{control_ip}:80", "127.0.0.1:9501", "127.0.0.1:9502"):
            assert target in detour_log.stdout + detour_log.stderr, target
        print("PASS dual-node HTTP, HTTPS, h2c, TCP, TLS-terminated TCP and underlay detour", flush=True)

        api("set", "--http", "8080", "--path", "/base/", SECOND)
        fetch(8080, "base/token", "second")
        docker("restart", server)
        wait_for(lambda: fetch(8080, "base/token", "first"), "configured baseline on restart")
        fetch(8080, "extra/token", "second")
        fetch(9901, "token", "first")
        print("PASS persistent API listeners, sibling path and configured baseline", flush=True)

        endpoint.pop("serve")
        config("server.json", settings)
        api("remove", "8080", "--path", "/base/")
        docker("restart", server)
        wait_for(lambda: fetch(8080, "extra/token", "second"), "persisted sibling path")
        assert not listed("http", "8080", "/base/")
        removed = request(8080, "base/token", False, "-o", "/dev/null", "-w", "%{http_code}")
        assert removed.returncode == 0 and removed.stdout == "404", (removed.stdout, removed.stderr)
        api("remove", "8080")
        assert not listed("http", "8080")
        assert request(8080, "extra/token").returncode != 0
        endpoint["serve"] = []
        config("server.json", settings)
        docker("restart", server)
        wait_for(lambda: fetch(8443, "grpc/token", "local", tls=True, grpc=True), "empty baseline on restart")
        assert not listed("http", "8080")
        fetch(9901, "token", "first")
        print("PASS path and port removal, omitted and empty baselines", flush=True)
    except Exception:
        for container in containers:
            log = docker("logs", "--tail", "35", container, check=False)
            print(container, log.stdout, log.stderr, flush=True)
        raise
    finally:
        for container in reversed(containers):
            docker("rm", "-f", container, check=False)
        docker("network", "rm", network)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--control-binary", type=Path, help="reuse a compiled control.go")
    parser.add_argument("--system-interface", action="store_true")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="serve-fixture-") as tmp:
        directory = Path(tmp).resolve()
        credentials(directory)
        control = args.control_binary.resolve() if args.control_binary else build_control(directory)
        exercise(directory, args.binary.resolve(strict=True), control, args.system_interface)
