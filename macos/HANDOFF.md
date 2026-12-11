# Shared Tailscale access to Master and Argo

Date: 2026-11-21

Status: Design handoff. Proxy deployment, DNS and certificate setup, access policies,
share invitations, application configuration, and device testing remain to be done.

## Goal and agreed scope

Give colleagues access to Master and Argo from devices that stay connected to their
personal Tailscale tailnets. The main use case is an iPhone or iPad, where switching
tailnets whenever Master is needed is inconvenient.

The preferred design is one dedicated proxy in the work tailnet, shared separately
with each colleague's personal Tailscale account. It needs one work Tailscale
connection. The earlier idea of a personal Linux jumpbox running both personal and
work Tailscale connections is an alternative, rather than the selected approach.

The agreed entry points are:

| Browser URL | Service |
| --- | --- |
| `https://master.external.unidy.io` | Master |
| `https://argo.external.unidy.io` | Argo CD |

Access must remain private through Tailscale. Share recipients should get only
these two web applications, with their normal application permissions. The proxy
must not provide general work-network access, SSH, database access, a Kubernetes
API endpoint, subnet routing, an exit node, or Tailscale Funnel.

The [existing Mac tooling](../README.md) runs a second userspace work daemon and
local proxies. This server-side design is separate from that setup.

## Proposed architecture

```text
iPhone / iPad / laptop in a personal tailnet
    |
    | HTTPS to master.external.unidy.io or argo.external.unidy.io
    | Access through a share accepted by the personal Tailscale user
    v
Dedicated proxy node in the work tailnet
    - HTTPS listener on its Tailscale interface
    - Only the two configured hostnames and fixed service targets
    - Browser TLS terminates here
    |
    | Separate, certificate-verified HTTPS connection over the work network
    v
Existing work ingress / gateway
    |-- master.unidy.io --> Master
    `-- argo.unidy.io   --> Argo CD
```

The proxy can be a small Linux VM or container with its own Tailscale identity.
Its physical location is flexible; its network identity belongs to the work
tailnet. Choose the deployment location and infrastructure repository during
implementation.

## Sharing and access policy

A work administrator shares the proxy node with each person's personal Tailscale
account. Each recipient accepts their own invitation and continues using their
personal tailnet on their devices. Link-based sharing grants access to the
recipient user, rather than everyone in that recipient's tailnet. Shares can be
revoked individually. See [Tailscale sharing](https://tailscale.com/docs/features/sharing).

Configure the effective work access policy to allow share recipients to reach
only TCP 443 on this node. Audit existing grants and ACLs first: adding a narrow
rule does not remove access already allowed by a broader rule. Check the
recipient tailnet's policy too. Verify current sharing support for the chosen
node identity and organization settings before provisioning it.

Bind the web listener to the Tailscale interface or enforce an equivalent firewall
boundary. Keep management listeners outside the shared access. Reject unknown
hostnames, forward-proxy CONNECT requests, and requests that supply arbitrary
upstream destinations. Select each upstream from fixed configuration, not from
an untrusted request header or URL. Restrict work-side egress to the destinations
and supporting services the proxy needs.

Everyone invited to this one proxy can potentially reach both web routes; the
applications retain their own authorization. If different people need different
network access to Master and Argo, port 443 on one shared node is insufficient
to express that split. Add application-aware authorization or use separate
shared nodes.

## DNS and shared IP collisions

The normal DNS setup is two DNS-only records pointing at the proxy's private
Tailscale IPv4 address. A publicly visible DNS record pointing at that private
address does not make the web service publicly reachable. Do not put a public
HTTP proxy or CDN in front of it. See [Tailscale DNS](https://tailscale.com/docs/reference/dns-in-tailscale).

Tailscale documents an important exception: a shared node normally has the same
IPv4 address in the recipient's tailnet, but it can receive a different address
there if the original address is already occupied when the share is accepted.
The address visible in each tailnet reaches the same proxy. See the IP behavior in the
[sharing documentation](https://tailscale.com/docs/features/sharing).

One public A record cannot return a different address for each recipient. Handle
this explicitly during onboarding:

1. Accept the share using the intended personal account.
2. Check the proxy's recipient-visible address and resolve both browser hostnames
   from a device using that account and personal tailnet.
3. If the address matches the public DNS answer, use the common records.
4. If Tailscale remapped the address, configure a DNS override in that personal
   tailnet so both names resolve to its recipient-visible proxy address.

The override requires a DNS resolver reachable by the recipient's devices and
appropriate restricted nameserver configuration in their personal tailnet.
Restrict it to the relevant names or `external.unidy.io`. MagicDNS does not allow
arbitrary custom records to be entered directly. The proxy's full MagicDNS name
is useful for checking shared-node resolution, but a public CNAME to that name
must be tested on the intended clients before treating it as an alternative
solution.

**A common URL with zero DNS setup for every possible recipient is not yet
guaranteed by this design.** Validate the collision handling in a pilot and
decide whether the per-tailnet override is acceptable before a wider rollout.
Changing the certificate or Kubernetes ingress does not solve this DNS issue.

## TLS and Kubernetes ingress

Certificates validate the hostname in the browser URL. Different recipient-visible
IP addresses do not require separate certificates or ingress objects for each
person. All recipients connect to the same proxy using the same hostname.

Use two separate TLS connections:

| Connection | TLS name and certificate |
| --- | --- |
| Browser to proxy for Master | `master.external.unidy.io` |
| Browser to proxy for Argo | `argo.external.unidy.io` |
| Proxy to work ingress for Master | `master.unidy.io` |
| Proxy to work ingress for Argo | `argo.unidy.io` |

The frontend certificate can contain both external names or cover
`*.external.unidy.io`. An existing certificate for `*.unidy.io` alone does not
cover these deeper names. Issue and renew it using DNS-01 validation so the
service can stay private. Keep narrowly scoped DNS credentials and certificate
private keys outside this repository. See
[Let's Encrypt DNS-01](https://letsencrypt.org/docs/challenge-types/#dns-01-challenge).

For upstream connections, dial the ingress through a verified work-side address
and set its TLS server name and HTTP `Host` to the corresponding existing service
name in the table. Verify the upstream certificate. The ingress sees the same
work-side connection and configured service name for every recipient; it needs
no knowledge of the personal tailnet's assigned destination address. Confirm the
actual upstream addresses and routing during implementation and record them in
the deployment configuration.

References: [Kubernetes ingress routing and TLS](https://kubernetes.io/docs/concepts/services-networking/ingress/)
and [Caddy upstream TLS configuration](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy#the-http-transport).
Caddy is an implementation option, not a selected dependency.

## Application URLs and authentication

Working TLS and ingress routing do not by themselves make a second hostname work
with an application. Inspect Master and the deployed Argo version for external
URL handling, allowed hosts and origins, cookie scope, redirects, and SSO callback
configuration.

The proxy should pass the original external host and HTTPS scheme through the
appropriate forwarded headers. Configure trusted proxies explicitly and replace
client-supplied forwarding headers at the boundary. Confirm that each application
uses those headers or its supported external URL settings correctly.

Argo documents `url` and `additionalUrls`; verify the installed version and the
actual authentication configuration before choosing settings. Identity-provider
callback allowlists may also need the new URL. See
[Argo CD URL configuration](https://argo-cd.readthedocs.io/en/stable/operator-manual/argocd-cm-yaml/).

Test that authentication completes on the external hostname and does not send the
browser back to a work-only hostname it cannot reach. Preserve existing entry
points while adding the aliases. If either application cannot support both URL
forms cleanly, resolve that application change before rollout; do not assume
rewriting the upstream `Host` fixes redirects, cookies, or SSO.

## Implementation sequence

1. Inventory the work ingress, DNS provider, certificate automation, application
   authentication settings, effective Tailscale policy, and deployment conventions.
2. Choose an isolated work-owned proxy node and a supported sharing identity.
   Configure its Tailscale-only listener and two fixed upstream routes.
3. Configure frontend certificate issuance and DNS for both external names.
   Establish the procedure for recipient-specific DNS overrides.
4. Add the application alias and authentication settings needed for both routes.
5. Review the effective access policy, including broader existing rules, before
   issuing pilot shares.
6. Pilot with the requester's personal account on iPhone and iPad, then a second
   colleague's personal tailnet. Validate the remapped-address case in a controlled
   environment before promising support for all tailnets.
7. Record the operational owner, renewal monitoring, invitation and revocation
   procedure, and DNS support process before inviting additional colleagues.

## Acceptance checks

- Both hostnames load with valid certificates from native iPhone and iPad browsers
  while connected to a personal tailnet, over both Wi-Fi and cellular networks.
- Master and Argo login, logout, redirects, sessions, and representative authorized
  workflows work under the external names. Exercise API requests and any streaming
  or WebSocket behavior the deployed apps use, with approved test data.
- A second recipient can use both routes from their own personal tailnet. Check
  the addresses each recipient sees and prove the DNS override procedure works
  for a remapped share.
- Unknown hostnames and arbitrary upstream requests are rejected. Share recipients
  cannot reach management ports, SSH, databases, the Kubernetes API, or other work
  resources through the proxy.
- A user without a share cannot connect, including another user in an invited
  person's personal tailnet. Revoking a pilot share removes that user's access.
- The HTTPS service is unreachable from the public internet. DNS-01 certificate
  renewal works while the listener remains private.
- Existing work URLs and the Mac's userspace work-tailnet setup continue to work.

## Rollout and rollback

Introduce the external aliases alongside the existing work entry points. Expand
from pilot recipients only after routing, authentication, and access checks pass.

To withdraw the service, revoke shares and stop its private listener, then remove
the added DNS records, recipient overrides, and application alias settings as
appropriate. Keep the existing work entry points operational. Recovery must keep
the services private rather than exposing a public listener as a fallback.

## Decisions still needed

- Where the proxy runs and which infrastructure repository owns it.
- Who operates the node, certificate renewals, and recipient onboarding.
- The supported sharing identity and effective work and recipient policies.
- Whether recipient-specific DNS setup is acceptable when a collision occurs.
- Which application and identity-provider settings allow both existing and
  external hostnames without disrupting current logins.
- Whether all invitees should have network reachability to both applications.
