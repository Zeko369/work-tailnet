# Work Tailnet for Raycast v2

A local Raycast v2 extension for choosing which macOS network services use the work-tailnet PAC.
It is a native UI over `~/.local/bin/tswork-pac`; the CLI remains the source of truth for backups
and mutations. Optional site shortcuts come from `~/.config/work-tailnet/config.json`.

## Use

Open **Manage Work Tailnet Routing** in Raycast. The current default-route service is shown first.
Press Return on a service to assign the work PAC, or to restore its previous automatic-proxy
configuration when the work PAC is already enabled.

The Action Panel also supports refresh, restore-all, configured work-site shortcuts, and copying
the PAC URL. Assigning to the personal Tailscale service or replacing a different PAC requires an
explicit confirmation.

## Local development / import

With Raycast Beta running:

```sh
npm install
npm run dev
```

The current Raycast development command imports the extension into Raycast v2 when v2 is running
and falls back to v1 otherwise. It remains locally installed after the development process stops.

Raycast v2 local-extension behavior is documented in the current manual:
<https://manual.raycast.com/extensions>.
