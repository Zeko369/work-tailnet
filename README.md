# work-tailnet

Run a second Tailscale connection on macOS alongside the personal Tailscale app, then opt selected
applications or network services into the second tailnet.

The standalone Homebrew `tailscaled` runs in userspace networking mode. It creates no second TUN
interface and does not replace system DNS or routes. Instead it exposes localhost proxies:

- SOCKS5: `127.0.0.1:1055`
- HTTP/HTTPS CONNECT: `127.0.0.1:1056`
- PAC server: `http://127.0.0.1:1057/proxy.pac`
- Optional per-MCP gateway: `http://127.0.0.1:54239`

The PAC sends only configured work destinations through the work tailnet. The MCP gateway is
opted into separately for each MCP by using its local URL. Neither installation nor gateway startup
changes application proxy variables. `tswork-run` explicitly opts one command into the raw proxies.

## Repository layout

```text
bin/                     CLI commands
macos/                   daemon, PAC, launch-agent, Firefox, and SSH tooling
cmd/tswork-mcp/           per-MCP gateway executable (Go standard library)
internal/gateway/        named routes, HTTPS forwarding, and transport tests
tests/                   private route configuration tests
raycast/                 local Raycast v2 extension
config.example.json      safe private-config template
install.sh               stable CLI and config links
```

## Private configuration

Copy `config.example.json` to a private location outside the repository. The default location is
`~/.config/work-tailnet/config.json`.

```json
{
  "hostname": "my-mac-work",
  "magicDnsSuffixes": ["example-tailnet.ts.net"],
  "proxyHosts": ["internal.example.com"],
  "sites": [
    { "title": "Internal Dashboard", "url": "https://dashboard.example-tailnet.ts.net" }
  ]
}
```

- `hostname` is the device name sent to the second tailnet.
- `magicDnsSuffixes` routes every subdomain of each suffix.
- `proxyHosts` routes only those exact DNS names.
- `sites` supplies optional shortcuts in the Raycast extension; it does not add PAC routes.

The renderer validates these values before starting services. No tailnet names, destinations,
authentication state, or generated PAC are stored in Git.

## Installation

Requirements: macOS, Homebrew, Python 3, the standalone `tailscale` formula, and `nmap` when using
the optional SSH integration.

```sh
brew install tailscale nmap
brew unlink tailscale
./install.sh --config-source /path/to/private-config.json
./macos/setup.sh
```

Keeping the formula unlinked prevents its CLI from shadowing the CLI shipped by the personal
Tailscale app. `tswork` always resolves the formula directly and controls the second socket.

## Commands

```sh
tswork status
tswork ping a-work-host
tswork-pac                 # interactive macOS network-service selector
tswork-pac list
tswork-pac enable "Wi-Fi"
tswork-pac restore "Wi-Fi"
tswork-pac restore-all
tswork-pac reload          # re-render the PAC and force clients to re-fetch it
tswork-run curl https://an-internal-host.example
tswork-mcp install        # build/install the optional MCP gateway (Go 1.25+)
tswork-mcp add dashboard https://internal.example.com/mcp
tswork-mcp list
```

`tswork-pac` saves each network service's previous automatic-proxy setting before changing it.
Restore operations put that exact setting back.

## Applying configuration changes

Run `tswork-pac reload` after editing `proxyHosts` or `magicDnsSuffixes`.

Clients cache the PAC script for as long as the system proxy *configuration* is unchanged, so
re-rendering the served file is invisible to them. Safari and other CFNetwork clients honour the
`no-store` response and pick up a new destination immediately; Chrome does not, and keeps
answering `DIRECT` for the new host until the configuration itself changes. `reload` re-renders
the PAC and then toggles the automatic-proxy state of every service that uses it, which is what
publishes that change.

Firefox and Zen hold their own cache of an explicitly configured PAC URL. Use Settings > Network
Settings > Reload, or restart the browser.

## Per-MCP gateway for Codex, Claude, and other local clients

Use a gateway URL **only for the MCP you want routed through the work tailnet**. No wrapper,
`HTTP_PROXY`, `HTTPS_PROXY`, launchd environment changes, or Claude-wide network settings are needed.
Model traffic, other MCPs, and other apps keep their normal networking.

```text
MCP configured as http://127.0.0.1:54239/mcp-proxy/dashboard
          --> local MCP gateway --> work Tailscale proxy --> HTTPS MCP endpoint

Every MCP with its original URL, model APIs, other applications --> unchanged
```

### Install and add a route

Install Go 1.25+ for the one-time build. The binary has no third-party dependencies and runs without
Go. The work Tailscale daemon must already be configured.

```sh
./install.sh
tswork-mcp install
tswork-mcp add dashboard https://internal.example.com/mcp
# http://127.0.0.1:54239/mcp-proxy/dashboard
```

With mise, use an installed Go version, e.g. `mise exec go@1.25.3 -- tswork-mcp install`.
`install` starts a user LaunchAgent and restarts it at login. It leaves Tailscale, browser PAC,
application settings, and the login-session environment alone.

`add` saves a named mapping under `mcpRoutes` in your existing private configuration:

```json
{
  "mcpRoutes": {
    "dashboard": "https://internal.example.com/mcp",
    "another-service": "https://another.example.com/api/mcp"
  }
}
```

The command preserves other config fields and symlinks. Names are unique: remove an existing name
before assigning a different target. Routes reload on every new request; existing streams continue
on their original upstream. `mcpRoutes` is independent of browser `proxyHosts`/`magicDnsSuffixes`.
Every configured gateway route uses the work Tailscale proxy; there is no direct fallback.

### What to put in the client

Use the printed local URL as that server's **HTTP/Streamable HTTP MCP URL**. Keep its existing
bearer token or other static authentication headers in the client. Do not put tokens in route names
or URLs.

Codex (`~/.codex/config.toml`, or the MCP settings UI of the tool running it):

```toml
[mcp_servers.dashboard]
url = "http://127.0.0.1:54239/mcp-proxy/dashboard"
# Keep the server's existing bearer_token_env_var or http_headers configuration.
```

Claude Code:

```sh
claude mcp add --scope user --transport http dashboard \
  http://127.0.0.1:54239/mcp-proxy/dashboard
```

For an existing entry, edit its URL and retain its authentication. A CLI-created entry can also
be project scoped; change the entry actually used by that project. Reconnect/restart the MCP client
after changing its URL. You do not need to restart its terminal server or IDE to inherit anything.

### Transport and authentication scope

The MVP supports **Streamable HTTP**: POST requests, JSON responses, streamed SSE responses, GET
streams, DELETE, session IDs, protocol headers, event resumption, and cancellation. It keeps the
upstream endpoint path/query and forwards origin authentication without storing it. Unlike an
opaque CONNECT tunnel, this gateway handles the HTTP request locally and makes a separate,
certificate-verified HTTPS request to the upstream through Tailscale. It installs no CA.

**Automatic OAuth is not bridged by this MVP.** Changing the MCP URL changes the resource identity;
OAuth discovery, registration, resource/audience validation, and callbacks need explicit gateway
support. Use a server-supported bearer/API-key configuration for now. Existing OAuth logins are
not automatically portable to the local URL. Legacy HTTP+SSE transports that announce a different
message endpoint are also outside this MVP. The gateway passes 401 challenges through; it does not
pretend to be an OAuth issuer. See the [MCP authorization specification](https://modelcontextprotocol.io/specification/2025-06-18/basic/authorization).

Only HTTPS upstreams are accepted. Unknown aliases, arbitrary target URLs, and forward-proxy
CONNECT requests are rejected. Requests must use the local Host; cross-origin browser requests
are rejected. The listener binds only `127.0.0.1`, so prefer that literal over `localhost` (which may
resolve to IPv6). Upstream redirects are rejected: configure the canonical endpoint instead.
There are no request logs. The gateway cannot serve clients running on another machine or in the
cloud, because their loopback address refers to their own environment.

### Manage and remove

```sh
tswork-mcp list              # local URLs only
tswork-mcp status
tswork-mcp check
tswork-mcp remove dashboard
tswork-mcp stop              # affects only MCPs using gateway URLs
```

`macos/uninstall.sh` also stops/removes the MCP LaunchAgent. Runtime state and the binary remain
until `--purge`; the private configuration is preserved.

If upgrading from the earlier experimental app-wide selector: restore its saved launchd/Claude
settings before removing it. Already-running processes keep inherited proxy variables until they
are restarted. The per-MCP gateway does not set or clear environment variables at startup.

### Development checks

```sh
go test -race ./...
go vet ./...
/usr/bin/python3 -m unittest discover -s tests -v
```

Tests use local HTTPS fixtures behind a fake work CONNECT proxy. They exercise TLS verification,
MCP methods/authentication/session headers, separate named endpoints, SSE/resumption/cancellation,
host/origin checks, redirects, live route edits, failed upstreams, and private-config preservation.

## Raycast v2

The local extension provides a native interface over `tswork-pac` and reads its optional work-site
shortcuts from the same private JSON configuration.

With Raycast v2 Beta running:

```sh
cd raycast
npm install
npm run dev
```

Raycast's current development command imports into v2 when v2 is running. The local extension
remains installed after stopping the development process. See the
[Raycast extensions manual](https://manual.raycast.com/extensions).

## Other integrations

- Run `macos/configure-firefox.sh [firefox|zen]` while that browser is closed for a Gecko-only PAC
  fallback. Firefox-based browsers do not reliably follow the macOS system PAC setting, so pointing
  the profile at the PAC URL directly is the dependable route.
- Add `macos/ssh-config-snippet.conf` near the top of `~/.ssh/config` and set `TS_WORK=1` only in
  project environments that should use the SOCKS proxy.
- Kubeconfig supports per-cluster `proxy-url` values. Test ordinary and streaming operations before
  relying on a proxy for `kubectl exec`, `attach`, or `port-forward`.

## Runtime state and uninstall

Authentication and runtime state stay under `~/.config/tailscale-work/`. The directory is mode
`0700`; sensitive files and the generated PAC are mode `0600`.

```sh
./macos/uninstall.sh
./macos/uninstall.sh --purge
```

The normal uninstall restores saved PAC settings and removes launch agents while retaining login
state and the formula. `--purge` also logs out, deletes runtime state, and uninstalls the formula.
Neither mode removes `~/.config/work-tailnet/config.json`.

## License

MIT
