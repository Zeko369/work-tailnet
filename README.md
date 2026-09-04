# work-tailnet

Run a second Tailscale connection on macOS alongside the personal Tailscale app, then opt selected
applications or network services into the second tailnet.

The standalone Homebrew `tailscaled` runs in userspace networking mode. It creates no second TUN
interface and does not replace system DNS or routes. Instead it exposes localhost proxies:

- SOCKS5: `127.0.0.1:1055`
- HTTP/HTTPS CONNECT: `127.0.0.1:1056`
- PAC server: `http://127.0.0.1:1057/proxy.pac`

Every destination not explicitly listed in the private configuration remains direct.

## Repository layout

```text
bin/                     CLI commands
macos/                   daemon, PAC, launch-agent, Firefox, and SSH tooling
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
