---
title: Services
weight: 30
---

## Traefik

Traefik is the HTTPS entry point for the local services.

Reference: [Traefik documentation](https://doc.traefik.io/traefik/).

```yaml
traefik:
  dashboard_enabled: true
  dashboard_hostname: "traefik.example.com"
  log_level: "INFO"
  access_logs: true
  local_tls_enabled: false
```

| Variable | Default/example | Purpose |
| --- | --- | --- |
| `traefik.dashboard_enabled` | `true` | Enables the Traefik dashboard route. |
| `traefik.dashboard_hostname` | `traefik.example.com` | Hostname used for the dashboard route. Usually matches `service_domains.traefik`. |
| `traefik.log_level` | `INFO` | Traefik log level. |
| `traefik.access_logs` | `true` | Enables access logs. |
| `traefik.local_tls_enabled` | `false` | Forces local CA certificates instead of ACME. Local TLS is also used in CI or when Cloudflare DNS/ACME inputs are missing. |

See [TLS Certificates]({{< relref "/docs/configuration/tls-certificates" >}})
for the complete local CA and Let's Encrypt activation procedures, client trust,
mode-selection rules, and verification commands.

## CrowdSec

CrowdSec is optional and disabled by default. When enabled, this deployment
runs a central Local API (LAPI) connected to CAPI. A local log acquisition
agent is opt-in; enable it to parse Traefik access logs and detect common HTTP
scanning, crawling, and brute-force patterns. Traefik consumes resulting
decisions through the CrowdSec middleware plugin. The LAPI has no published
container port: Traefik reaches it over a private network, while a separate
outbound-only network is used for CAPI.

```yaml
crowdsec:
  enabled: true
  agent:
    enabled: false
    collections:
      - crowdsecurity/traefik
    fast_http_probing:
      enabled: false
      capacity: 3
      leakspeed: "10s"
  remediation:
    ban_duration: "4h"
  capi:
    enabled: true
  lapi:
    allowed_cidrs:
      - "192.168.1.0/24"
  traefik_bouncer:
    plugin_version: "v1.4.5"
    update_interval_seconds: 60
  openbao:
    mount: "secret"
    path_prefix: "crowdsec"
```

| Variable | Default/example | Purpose |
| --- | --- | --- |
| `crowdsec.enabled` | `false` | Deploys the LAPI and enables Traefik enforcement. |
| `crowdsec.agent.enabled` | `false` | Acquires Traefik access logs and enables automatic HTTP attack detection. |
| `crowdsec.agent.collections[]` | `crowdsecurity/traefik` | CrowdSec collection installed for Traefik parsing and HTTP scenarios. Keep the Traefik collection when acquisition is enabled. |
| `crowdsec.agent.fast_http_probing.enabled` | `false` | Adds an optional lower-threshold HTTP probing scenario alongside the collection scenarios. |
| `crowdsec.agent.fast_http_probing.capacity` | `3` | Distinct matching error paths required by the optional fast scenario. |
| `crowdsec.agent.fast_http_probing.leakspeed` | `10s` | How quickly events leave the optional fast scenario bucket. |
| `crowdsec.capi.enabled` | `true` | Registers the LAPI with CAPI. Disable only for offline or CI environments. |
| `crowdsec.lapi.allowed_cidrs[]` | `192.168.1.0/24` | Source networks allowed to reach the HTTPS LAPI route. An empty list is rejected. |
| `crowdsec.remediation.ban_duration` | `4h` | Ban duration for IP and range remediation profiles. |
| `crowdsec.traefik_bouncer.plugin_version` | `v1.4.5` | Pinned Traefik plugin version. |
| `crowdsec.traefik_bouncer.update_interval_seconds` | `60` | Stream-mode decision refresh interval. |
| `crowdsec.openbao.mount` | `secret` | Existing KV-v2 mount receiving CrowdSec credentials. |
| `crowdsec.openbao.path_prefix` | `crowdsec` | Prefix for bouncer, CAPI, and local machine credentials. |

Traefik protects every managed service in stream mode. `updateMaxFailure=-1`
keeps routes available when the LAPI cannot be reached. The middleware is
attached to both HTTPS entrypoints, so it is automatically prepended to every
router, including routes added later. The LAPI route is safe to protect because
the plugin reaches `crowdsec:8080` directly over its private Docker network.

The bouncer key is generated on the node, stored locally with mode `0600`, and
published to `secret/crowdsec/bouncers/traefik`. When CAPI is enabled, its credentials are published
to `secret/crowdsec/capi`; local machine credentials, when generated, are stored
under `secret/crowdsec/lapi/machine`. Secret-bearing Ansible operations are
redacted.

`service_domains.crowdsec` is added to the local certificate and should have a
local DNS record pointing to the admin node. It is deliberately omitted from
the Cloudflare Tunnel. Future Talos bouncers should receive individual LAPI
keys; do not reuse the admin-node Traefik key.

See [CrowdSec and Traefik]({{< relref "/docs/configuration/crowdsec" >}}) for
the ingress architecture, Cloudflare client-IP handling, verification commands,
credential paths, failure behavior, and operational procedures.

## Internal DNS

The selected provider creates missing local DNS records and validates that
they resolve to the expected IP. The repository configures an existing DNS
server; it does not deploy Pi-hole or AdGuard Home.

References: [Pi-hole](https://docs.pi-hole.net/) and
[AdGuard Home](https://github.com/AdguardTeam/AdGuardHome).

```yaml
dns:
  enabled: true
  provider: "pihole" # or "adguardhome"
  records:
    - name: "harbor.example.com"
      ip: "{{ admin_node_lan_ip }}"

pihole:
  api_version: "auto"
  url: "http://pihole.local/admin"
  api_url: "http://pihole.local"

adguardhome:
  api_url: "http://adguardhome.local"
  username: "admin"
  validate_certs: true
```

Store `pihole.api_token` or `adguardhome.password` in encrypted secrets. The
AdGuard Home integration uses its HTTP API to list and add DNS rewrites.

| Variable | Default/example | Purpose |
| --- | --- | --- |
| `dns.enabled` | `true` | Enables internal DNS record management and validation. Defaults to legacy `pihole.enabled` when omitted. |
| `dns.provider` | `pihole` | Selects `pihole` or `adguardhome`. |
| `dns.records[].name` | `harbor.example.com` | DNS name to create or validate. |
| `dns.records[].ip` | `{{ admin_node_lan_ip }}` | Target IP for the DNS record. |
| `pihole.api_version` | `auto` | API mode used by the role. Supported values are `auto`, `v5`, and `v6`. |
| `pihole.url` | `http://pihole.local/admin` | Pi-hole admin UI URL. |
| `pihole.api_url` | `http://pihole.local` | Base URL used for Pi-hole API calls. |
| `pihole.api_token` | secret | Pi-hole API token stored in encrypted secrets. |
| `adguardhome.api_url` | `http://adguardhome.local` | AdGuard Home base API URL. |
| `adguardhome.username` | `admin` | AdGuard Home API username. |
| `adguardhome.password` | secret | AdGuard Home API password stored in encrypted secrets. |
| `adguardhome.validate_certs` | `true` outside CI | Validates TLS certificates for AdGuard Home API calls. |

For existing config repositories, `pihole.dns_records` remains a fallback when
`dns.records` is omitted. Traefik external services can use `local_dns: true`;
the legacy `pihole_dns` option remains supported.

## Cloudflare Tunnel

Cloudflare Tunnel exposes services through Cloudflare without opening inbound ports directly to the node.

Reference: [Cloudflare Tunnel documentation](https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/).

See [Cloudflare Tunnel Credentials](../cloudflare-tunnel-credentials/) for the locally-managed tunnel creation procedure, required permissions, SOPS storage, and public DNS routes.

Store tunnel identifiers, account IDs, API tokens, and credentials JSON in encrypted secrets.

| Variable | Secret | Purpose |
| --- | --- | --- |
| `cloudflare.tunnel_id` | yes | Tunnel UUID passed to the locally-managed cloudflared process. |
| `cloudflare.account_id` | yes | Account identifier reserved for Cloudflare API workflows; it is not consumed by the current deployment role. |
| `cloudflare.dns_api_token` | yes | DNS API token used for managed tunnel CNAME records and by Traefik ACME DNS challenge when available. |
| `cloudflare.credentials_json` | yes | Tunnel-specific credentials generated by `cloudflared tunnel create` and mounted read-only in the container. |
| `cloudflare.origin_network.subnet` | no | Dedicated internal Docker subnet between cloudflared and Traefik. Defaults to `172.31.255.0/29`. |
| `cloudflare.origin_network.traefik_ip` | no | Fixed Traefik origin address. Defaults to `172.31.255.2`. |
| `cloudflare.origin_network.cloudflared_ip` | no | Fixed connector address trusted for forwarded client headers. Defaults to `172.31.255.3`. |
| `cloudflare.dns.enabled` | no | Enables idempotent, exact CNAME management for the published tunnel hostnames. Defaults to `false`. |
| `cloudflare.dns.zone` | no | Cloudflare DNS zone containing every managed hostname. |

## Keycloak

Keycloak configuration is controlled by `keycloak_config`.

Reference: [Keycloak documentation](https://www.keycloak.org/documentation).

```yaml
keycloak_config:
  enabled: true
  realm:
    name: "homelab"
    display_name: "Homelab"
  realm_roles:
    - "admin"
```

| Variable | Default/example | Purpose |
| --- | --- | --- |
| `keycloak_config.enabled` | `false` | Enables Keycloak realm, client, group, and user configuration. |
| `keycloak_config.realm.name` | `homelab` | Realm name. |
| `keycloak_config.realm.display_name` | `Homelab` | Realm display name. |
| `keycloak_config.realm.ssl_required` | `external` | Realm SSL policy. |
| `keycloak_config.realm_roles[]` | `[]` | Realm roles to create. |
| `keycloak_config.groups[]` | `[]` | Group names to create. |
| `keycloak_config.clients[]` | `[]` | Extra or overriding OIDC client definitions. Matching Harbor, OpenBao, or Gitea clients are merged with managed defaults. |
| `keycloak_config.clients[].client_id` | required | Keycloak client ID. |
| `keycloak_config.clients[].name` | `client_id` | Display name for the client. |
| `keycloak_config.clients[].enabled` | `true` | Enables the client. |
| `keycloak_config.clients[].public` | `false` | Creates a public client when true. |
| `keycloak_config.clients[].client_authenticator_type` | module default | Client authenticator type, such as `client-secret`. |
| `keycloak_config.clients[].standard_flow_enabled` | `true` | Enables authorization code flow. |
| `keycloak_config.clients[].direct_access_grants_enabled` | `false` | Enables direct access grants. |
| `keycloak_config.clients[].service_accounts_enabled` | `false` | Enables service accounts. |
| `keycloak_config.clients[].redirect_uris` | `[]` | Valid redirect URIs. |
| `keycloak_config.clients[].web_origins` | `[]` | Allowed web origins. |
| `keycloak_config.clients[].root_url` | unset | Optional root URL. |
| `keycloak_config.clients[].base_url` | unset | Optional base URL. |
| `keycloak_config.clients[].protocol_mappers` | managed clients include groups mapper | Protocol mappers passed to Keycloak. |
| `keycloak_config.clients[].secret` | from `oidc_clients` for managed clients | Client secret. Store encrypted. |
| `keycloak_config.clients[].openbao.mount` | unset | KV-v2 mount where the generated or configured client credentials are published. Defining `openbao` requires a confidential client. |
| `keycloak_config.clients[].openbao.path` | unset | Secret path below the KV-v2 mount. The stored fields include `client_id`, `client_secret`, `realm`, `url`, `base_path`, `token_url`, and a ready-to-copy `credentials` JSON value. |
| `keycloak_config.users[]` | `[]` | Users to create and optionally assign realm roles and groups. Passwords belong in encrypted secrets. |
| `keycloak_config.users[].username` | required | Username for a managed user. |
| `keycloak_config.users[].enabled` | `true` | Enables the user. |
| `keycloak_config.users[].email` | unset | User email. |
| `keycloak_config.users[].first_name` | unset | User first name. |
| `keycloak_config.users[].last_name` | unset | User last name. |
| `keycloak_config.users[].email_verified` | `false` | Marks the email as verified. |
| `keycloak_config.users[].password` | unset | Password to set or rotate. Store encrypted. |
| `keycloak_config.users[].temporary_password` | `false` | Marks the password as temporary. |
| `keycloak_config.users[].realm_roles` | `[]` | Realm roles to assign to the user. |
| `keycloak_config.users[].groups` | `[]` | Existing group names to assign to the user. |
| `keycloak_config_url` | `https://{{ service_domains.keycloak }}` | Role default for the Keycloak API base URL. |

### Crossplane realm management client

The optional realm management client is created in the Keycloak `master` realm,
because a client in `homelab` cannot administer other realms. The example grants
the global `admin` role to its service account. Treat the resulting credentials
as server-administrator credentials and restrict the OpenBao path accordingly.

```yaml
keycloak_config:
  realm_management:
    enabled: true
    client_id: "crossplane-keycloak"
    realm_roles:
      - "admin"
    openbao:
      mount: "secret"
      path: "crossplane/keycloak"
    rotation:
      period_seconds: 604800
      overlap_seconds: 172800
      renew_before_seconds: 3600

openbao_config:
  secret_engines:
    - path: "secret"
      type: "kv-v2"
```

Keycloak client-secret rotation is enabled only when this integration is active.
The feature is preview in Keycloak 26. A dedicated client role scopes the rotation
policy to the Crossplane client. Convergence rotates the secret during the final
hour of its seven-day lifetime, writes the new value to OpenBao immediately, and
keeps the previous Keycloak secret valid for two days. External Secrets should
refresh the target Kubernetes Secret more frequently than the two-day overlap.
Copy the OpenBao `credentials` property to the Kubernetes Secret key referenced
by `ProviderConfig.spec.credentials.secretRef.key`.

When Keycloak provides the `kc-admin-api` client scope, convergence assigns it as
a default scope on this client so its `client_credentials` token can call the
Admin REST API. Older Keycloak versions without that built-in scope continue
without the assignment.

| Variable | Default | Purpose |
| --- | --- | --- |
| `keycloak_config.realm_management.enabled` | `false` | Creates the Crossplane service-account client in `master` and enables managed rotation. |
| `keycloak_config.realm_management.client_id` | `crossplane-keycloak` | Confidential client ID used by Crossplane. |
| `keycloak_config.realm_management.realm_roles[]` | `[admin]` | Direct master realm roles assigned to the service account. `admin` can manage every realm. |
| `keycloak_config.realm_management.openbao.mount` | `secret` | Configured KV-v2 mount receiving the active credentials. |
| `keycloak_config.realm_management.openbao.path` | `crossplane/keycloak` | Secret path read by External Secrets. |
| `keycloak_config.realm_management.rotation.period_seconds` | `604800` | Main secret lifetime and approximate rotation interval (seven days). |
| `keycloak_config.realm_management.rotation.overlap_seconds` | `172800` | Validity retained for the previous secret after rotation (two days). |
| `keycloak_config.realm_management.rotation.renew_before_seconds` | `3600` | Rotation window before the main secret expires. |

## OIDC clients

Shared OIDC client IDs and secrets are defined once through `oidc_clients`.

```yaml
oidc_clients:
  harbor:
    client_id: "harbor"
    client_secret: "{{ vault_oidc_harbor_client_secret }}"
  openbao:
    client_id: "openbao"
    client_secret: "{{ vault_oidc_openbao_client_secret }}"
  gitea:
    client_id: "gitea"
    client_secret: "{{ vault_oidc_gitea_client_secret }}"
  crowdsec_web_ui:
    client_id: "crowdsec-web-ui"
    client_secret: "{{ vault_oidc_crowdsec_web_ui_client_secret }}"
```

| Variable | Default in CI | Required outside CI | Purpose |
| --- | --- | --- | --- |
| `oidc_clients.harbor.client_id` | `harbor` | when Harbor OIDC is enabled | Client ID managed in Keycloak and configured in Harbor. |
| `oidc_clients.harbor.client_secret` | CI placeholder | when Harbor OIDC is enabled | Harbor OIDC client secret. Store encrypted. |
| `oidc_clients.openbao.client_id` | `openbao` | when OpenBao OIDC is enabled | Client ID managed in Keycloak and configured in OpenBao. |
| `oidc_clients.openbao.client_secret` | CI placeholder | when OpenBao OIDC is enabled | OpenBao OIDC client secret. Store encrypted. |
| `oidc_clients.gitea.client_id` | `gitea` | when Gitea OIDC is enabled | Client ID managed in Keycloak and configured in Gitea. |
| `oidc_clients.gitea.client_secret` | CI placeholder | when Gitea OIDC is enabled | Gitea OIDC client secret. Store encrypted. |
| `oidc_clients.crowdsec_web_ui.client_id` | `crowdsec-web-ui` | when the CrowdSec Web UI OIDC is enabled | Client ID managed in Keycloak and configured in the Web UI. |
| `oidc_clients.crowdsec_web_ui.client_secret` | CI placeholder | when the CrowdSec Web UI OIDC is enabled | Web UI OIDC client secret. Store encrypted. |

## OpenBao

OpenBao can be configured with secret engines and OIDC authentication.

Reference: [OpenBao documentation](https://openbao.org/docs/).

```yaml
openbao_config:
  enabled: true
  secret_engines:
    - path: "secret"
      type: "kv-v2"
  oidc:
    enabled: true
    discovery_url: "https://keycloak.example.com/realms/homelab"
    default_role: "default"
    roles:
      - name: "admin"
        group: "admin"
        secret_engines:
          - "secret"
```

| Variable | Default/example | Purpose |
| --- | --- | --- |
| `openbao_config.enabled` | `false` | Enables OpenBao post-start configuration. |
| `openbao_config.root_token` | empty string | Root token fallback. `openbao.root_token` from secrets takes precedence. |
| `openbao_config.secret_engines[]` | `[]` | Secret engines to enable. Each item requires `path` and `type`. |
| `openbao_config.oidc.enabled` | `false` | Enables OIDC auth method configuration. |
| `openbao_config.oidc.discovery_url` | Keycloak realm URL | OIDC discovery issuer URL. |
| `openbao_config.oidc.discovery_ca_pem` | unset | Inline CA bundle for OIDC discovery. |
| `openbao_config.oidc.discovery_ca_file` | `/srv/admin/certs/ca.pem` | CA file read when inline CA PEM is not set. |
| `openbao_config.oidc.default_role` | `default` | Default OIDC role. |
| `openbao_config.oidc.role.name` | `default` | OIDC role name to create. |
| `openbao_config.oidc.role.user_claim` | `sub` | Claim used as the user identity. |
| `openbao_config.oidc.role.groups_claim` | `groups` | Claim used for groups. |
| `openbao_config.oidc.role.allowed_redirect_uris` | `[]` | Allowed OIDC callback URLs. |
| `openbao_config.oidc.role.bound_audiences` | `[]` | Accepted token audiences. |
| `openbao_config.oidc.role.policies` | ignored | Legacy field. The default OIDC role is always limited to `["default"]`. |
| `openbao_operation_token_period_seconds` | `2592000` (30 days) | Period assigned to the dedicated backup and restore tokens. |
| `openbao_operation_token_renew_before_seconds` | `604800` (7 days) | Remaining lifetime at which convergence renews an operation token. |

Convergence reconciles the dedicated backup and restore tokens without logging
their values. Valid periodic tokens are renewed before expiry. Missing, expired,
non-renewable, or incorrectly scoped tokens are replaced atomically and the old
token is revoked only after the replacement has been validated and persisted.
| `openbao_config.oidc.roles[]` | `[]` | Explicit OIDC roles that grant access to KV-v2 secret engines. Each item requires `name`, `group`, and `secret_engines`. |
| `openbao_config.oidc.roles[].name` | example: `admin` | OpenBao OIDC role name and suffix for the generated `oidc-<name>` ACL policy. |
| `openbao_config.oidc.roles[].group` | example: `admin` | Required OIDC `groups` claim value for the role. |
| `openbao_config.oidc.roles[].secret_engines[]` | example: `secret` | KV-v2 secret engine paths to administer. Paths are normalized with a trailing slash and must exist in `openbao_config.secret_engines`. |
| `openbao_config_url` | `https://{{ service_domains.openbao }}` | Role default for the OpenBao API base URL. |
| `openbao_config_validate_certs` | `false` | TLS certificate validation setting for OpenBao configuration API calls. |

### AppRole machine authentication

Set `openbao_config.approles` to provision native OpenBao AppRoles. The default
is `[]`, so existing environments do not enable this backend. Each entry grants
read access to data and read/list access to metadata in the named KV-v2 engines;
it does not grant write or administrative access. Engines must already be
declared in `openbao_config.secret_engines`. Auth is mounted at `approle` and the
managed policy is named `approle-<name>`.

```yaml
openbao_config:
  enabled: true
  secret_engines:
    - path: secret
      type: kv-v2
    - path: homelab
      type: kv-v2
  approles:
    - name: talos-homelab
      secret_engines: [secret, homelab]
      rotation_id: "v1"
      token_ttl: 3600
      token_max_ttl: 14400
      openbao:
        mount: secret
        path: approles/talos-homelab
```

`name`, `secret_engines`, `rotation_id`, and `openbao.mount/path` are required.
Names and mount names use letters, digits, underscores and hyphens. Credential
paths use these characters with slash-separated segments. Names and destinations
must be unique. `token_ttl` defaults to 3600 seconds and `token_max_ttl` to 14400
seconds; the latter is also the explicit token lifetime limit.

RoleID and SecretID are both required for login. SecretIDs have no expiration or
usage limit. Session tokens have unlimited uses within their TTL. Convergence
keeps valid credentials, updates drifted role settings and policies, and rotates
credentials when `rotation_id` changes or the saved SecretID is missing, revoked,
or incompatible with the unlimited SecretID lifetime/usage settings.

The credential destination contains `role_id`, `secret_id`, `secret_id_accessor`,
`rotation_id`, and `previous_secret_id_accessors`. This is generated runtime data;
no new SOPS input is required. Do not place generated credentials in Git or logs.
A role that can read the destination engine can also read its own credentials.
Removing an entry from configuration does not delete its role, policy, or tokens.

#### External Secrets bootstrap

Use the Vault provider with your OpenBao HTTPS URL, `version: v2`, and
`auth.appRole.path: approle`. Set `auth.appRole.roleId` from the stored `role_id`;
`auth.appRole.secretRef` must reference a separately bootstrapped Kubernetes
Secret containing the `secret_id`. Use one SecretStore or ClusterSecretStore per
KV mount (`spec.provider.vault.path: secret` or `homelab`). A ClusterSecretStore's
SecretID reference also needs a namespace. Keep TLS certificate verification
enabled and use your existing trusted CA configuration.

Retrieve fields through an authorized local OpenBao session and redirect them to
private files rather than the terminal or captured output. For example, with an
already authenticated `bao` CLI, create files in a private temporary directory:

```bash
umask 077
credential_dir=$(mktemp -d)
bao kv get -mount=secret -field=role_id approles/talos-homelab > "$credential_dir/role_id"
bao kv get -mount=secret -field=secret_id approles/talos-homelab > "$credential_dir/secret_id"
```

Transfer these values through the cluster's approved bootstrap workflow and
remove the temporary files afterwards. This repository does not deploy Kubernetes
Secrets, SecretStores or ExternalSecrets. Bootstrap cannot depend on the store
that needs these same credentials to authenticate.

#### Explicit credential rotation

1. Change the entry's `rotation_id` and converge. OpenBao receives a new SecretID;
   previously valid accessors are retained in `previous_secret_id_accessors`.
2. Retrieve the newly published credentials and update the consumer's bootstrap
   Secret. The previous SecretID remains usable during this transition.
3. After the consumer switches, revoke each superseded SecretID via
   `auth/approle/role/<name>/secret-id-accessor/destroy`, passing its accessor from
   `previous_secret_id_accessors` using an authorized local workflow. Never revoke
   the current `secret_id_accessor`. The saved list is an audit record and may
   include accessors already revoked.

Revoking a SecretID prevents future logins but does not revoke session tokens
already issued from it; these remain bounded by their explicit maximum TTL.
If publication fails after generation, rerun convergence to recover; the failed
attempt may leave an unpublished SecretID, which an operator can revoke by
comparing the role's accessors with the published current and previous accessors.

## Harbor

Harbor supports OIDC, registry mirror proxy-cache projects, and independently
managed system robot tokens for cluster pulls and build-host pushes.

Reference: [Harbor documentation](https://goharbor.io/docs/).

```yaml
harbor_config:
  enabled: true
  robot_tokens:
    - name: "cluster-pull"
      projects: ["*"]
      mode: "pull"
      rotation_id: "initial"
      openbao:
        mount: "secret"
        path: "shared/harbor/cluster-pull"
    - name: "build-host"
      projects: ["dockerhub", "quay"]
      mode: "pull_push"
      rotation_id: "initial"
      openbao:
        mount: "secret"
        path: "shared/harbor/build-host"
  oidc:
    enabled: true
    endpoint: "https://keycloak.example.com/realms/homelab"
    user_claim: "preferred_username"
    groups_claim: "groups"
  registry_mirrors: []
```

Each declaration owns one Harbor robot and one OpenBao value. Removing an item
or setting `enabled: false` stops its reconciliation but does not revoke an
already-created credential; disable or delete the robot in Harbor and remove
its OpenBao value when decommissioning a consumer.

| Variable | Default/example | Purpose |
| --- | --- | --- |
| `harbor_config.enabled` | `false` | Enables Harbor API configuration. |
| `harbor_config.validate_certs` | `{{ not ci_mode }}` | TLS validation for Harbor API calls. |
| `harbor_config.validate_registry_mirrors` | `false` | Default validation toggle for mirror pull checks. |
| `harbor_config.robot_tokens[]` | `[]` | System robot tokens to reconcile. Each enabled item needs a unique name and OpenBao path. |
| `harbor_config.robot_tokens[].enabled` | `true` | Skips reconciliation for this item when false; it does not revoke an existing robot. |
| `harbor_config.robot_tokens[].name` | required | Robot name before Harbor applies its configured robot prefix. |
| `harbor_config.robot_tokens[].projects` | required | Project names granted to the robot. Use `["*"]` alone for every project. |
| `harbor_config.robot_tokens[].mode` | `pull` or `pull_push` | Grants repository pull only, or both pull and push, for every selected project. |
| `harbor_config.robot_tokens[].rotation_id` | required | Operator-controlled generation identifier. Change it to refresh only this robot password and republish its OpenBao value. |
| `harbor_config.robot_tokens[].openbao.mount` | example: `secret` | Existing KV-v2 mount receiving the credential. |
| `harbor_config.robot_tokens[].openbao.path` | required | Unique KV-v2 path receiving registry fields, scope metadata, and a Kubernetes `.dockerconfigjson` document. |
| `harbor_config.oidc.enabled` | `false` | Enables Harbor OIDC configuration. |
| `harbor_config.oidc.endpoint` | Keycloak realm URL | OIDC issuer endpoint. |
| `harbor_config.oidc.verify_cert` | `{{ not ci_mode }}` | Tells Harbor whether to verify the OIDC provider certificate. |
| `harbor_config.oidc.auto_onboard` | `true` | Automatically creates Harbor users after OIDC login. |
| `harbor_config.oidc.scope` | `openid,profile,email,offline_access` | OIDC scopes. Must include `offline_access`. |
| `harbor_config.oidc.user_claim` | `preferred_username` | Claim Harbor uses as the username. |
| `harbor_config.oidc.groups_claim` | `groups` | Claim Harbor uses for groups. |
| `harbor_config.oidc.admin_group` | empty string | Group granted Harbor admin access. |
| `harbor_config.registry_mirrors[]` | `[]` | Proxy-cache registry declarations. |
| `harbor_config.registry_mirrors[].name` | required | Harbor registry endpoint name. |
| `harbor_config.registry_mirrors[].project_name` | mirror `name` | Harbor project name for the proxy cache. |
| `harbor_config.registry_mirrors[].type` | `docker-hub` | Registry type. Supported values: `docker-hub`, `docker-registry`, `github-ghcr`, `harbor`, `quay`. |
| `harbor_config.registry_mirrors[].url` | required | Upstream registry URL. |
| `harbor_config.registry_mirrors[].public` | example value | Whether the proxy-cache project is public. |
| `harbor_config.registry_mirrors[].username` | unset | Upstream registry username for private mirrors. Store encrypted when sensitive. |
| `harbor_config.registry_mirrors[].password` | unset | Upstream registry password/token for private mirrors. Store encrypted. |
| `harbor_config.registry_mirrors[].validation.enabled` | `harbor_config.validate_registry_mirrors` | Enables a test pull through the mirror. |
| `harbor_config.registry_mirrors[].validation.image` | required when validation is enabled | Dedicated image path used for mirror validation. Its exact local Docker reference is refreshed before each validation pull so Harbor cannot be bypassed by the local image cache. |
| `harbor_config.registry_mirrors[].validation.username` | unset | Harbor username used by validation pull when needed. |
| `harbor_config.registry_mirrors[].validation.password` | unset | Harbor password/token used by validation pull when needed. |

The published value contains `registry`, `username`, `password`, `auth`,
`rotation_id`, and `.dockerconfigjson`. External Secrets can map the last field
directly into a Kubernetes Secret of type `kubernetes.io/dockerconfigjson`.
After writing, convergence reads the value back from OpenBao and checks that
Harbor accepts its robot credentials through the registry token service. If the
stored credential is rejected and `rotation_id` is unchanged, convergence sets
the Harbor robot secret back to the exact password in OpenBao and verifies it
again. It does not write a new password to OpenBao or rotate the secret in this
repair path. If the repair is rejected, convergence fails and an operator can
request a rotation by changing `rotation_id`. Harbor does not expose an existing
robot password, so the OpenBao copy is the recoverable source. Keep pull paths
readable only by the cluster AppRoles that need registry access.

Rotation is operator-triggered: update the robot's `rotation_id` in the private
configuration repository and run convergence. There is no scheduled or
automatic password rotation. After convergence succeeds, verify that each
consumer has refreshed its copy from OpenBao before removing any older
credential from service.

## Gitea

Gitea supports OIDC, a validation repository/issue used by restore checks, an
optional instance-wide Actions runner registration token, and an optional
personal access token for Cloudbase GARM. GARM requires the `write:repository`
and `write:organization` scopes for Gitea credentials. See
[Cloudbase GARM credential requirements](https://github.com/cloudbase/garm/blob/main/doc/credentials.md).

Reference: [Gitea documentation](https://docs.gitea.com/).

Gitea webhook delivery can optionally reach one private IPv4 address. Leave
`gitea_webhook_allowed_ip` empty to preserve the default. When set, it accepts
one literal IPv4 address only (no list or CIDR); for example, set
`gitea_webhook_allowed_ip: "192.0.2.65"` in the private configuration repo,
replacing the documentation-only address with the intended destination.
The Compose environment uses Gitea's webhook-scoped
`GITEA__webhook__ALLOWED_HOST_LIST` setting. With Gitea's default lax egress
mode, public destinations remain allowed and only the listed private address
is added. To revoke access, set the value to an empty string and reconverge;
Compose writes an explicit empty webhook setting so a previously persisted
`app.ini` value is cleared too.

Individual user accounts use `limited` visibility by default and can select
`limited` or `private`. During normal convergence with `gitea_config.enabled`,
existing public user accounts are migrated to `limited` through the Gitea
administrator API. Accounts already marked `limited` or `private` keep their
visibility. The Explore Users page and its search API are disabled for all
visitors. Anonymous users also receive no individual accounts from the
autocomplete endpoint. Authenticated users can still search for users when
adding members to organization teams, and administrators can list accounts
through the administration interface.

Organization visibility is managed independently. Anonymous visitors can browse
public organizations and their public repositories. Personal repositories and
profiles of limited users require authentication, even when a personal
repository itself is marked public. Publish repositories intended for anonymous
access under a public organization.

```yaml
gitea_config:
  enabled: true
  forge_pages_oauth:
    enabled: false
    name: "Forge Pages"
    redirect_uri: "https://pages.example.com/callback"
    openbao:
      mount: "homelab"
      path: "gitea/forge-pages"
  actions_runner_registration_token:
    enabled: true
    openbao:
      mount: "homelab"
      path: "gitea/actions/runner"
  garm_token:
    enabled: true
    name: "garm-token"
    scopes: ["write:repository", "write:organization"]
    rotation_id: "initial"
    openbao:
      mount: "homelab"
      path: "gitea/runner"
  oidc:
    enabled: true
    name: "keycloak"
    discovery_url: "https://keycloak.example.com/realms/homelab/.well-known/openid-configuration"
```

| Variable | Default/example | Purpose |
| --- | --- | --- |
| `gitea_config.enabled` | `false` | Enables Gitea API and admin CLI configuration. |
| `gitea_webhook_allowed_ip` | empty | Optional single IPv4 address Gitea may call on a private network. Public webhook destinations remain available; lists and CIDRs are rejected. |
| `gitea_config.validate_certs` | `{{ not ci_mode }}` | TLS validation for Gitea API calls. |
| `gitea_config.forge_pages_oauth.enabled` | `false` | Provisions a confidential OAuth client for the external Forge Pages service. |
| `gitea_config.forge_pages_oauth.name` | `Forge Pages` | Application name owned by the configured Gitea administrator. |
| `gitea_config.forge_pages_oauth.redirect_uri` | `https://pages.example.com/callback` | Exact HTTPS callback registered with Gitea. |
| `gitea_config.forge_pages_oauth.openbao.mount` | `homelab` | Declared OpenBao KV-v2 mount. |
| `gitea_config.forge_pages_oauth.openbao.path` | `gitea/forge-pages` | Dedicated KV-v2 record containing `client_id` and `client_secret`. |
| `gitea_config.actions_runner_registration_token.enabled` | `false` | Publishes the instance-wide Gitea Actions runner registration token to OpenBao. |
| `gitea_config.actions_runner_registration_token.openbao.mount` | `homelab` | Existing KV-v2 OpenBao mount. Declare it under `openbao_config.secret_engines`. |
| `gitea_config.actions_runner_registration_token.openbao.path` | `gitea/actions/runner` | KV-v2 path receiving the instance registration token in its `token` field. |
| `gitea_config.garm_token.enabled` | `false` | Creates and publishes a Gitea PAT for Cloudbase GARM. |
| `gitea_config.garm_token.name` | `garm-token` | Base name for the Gitea PAT; the rotation ID is appended so replacement token names remain unique. |
| `gitea_config.garm_token.scopes` | `write:repository`, `write:organization` | Gitea scopes required by GARM. Both are required. |
| `gitea_config.garm_token.rotation_id` | empty | Required when enabled. Change it to create and publish a replacement PAT. |
| `gitea_config.garm_token.openbao.mount` | `homelab` | Existing KV-v2 OpenBao mount. Declare it under `openbao_config.secret_engines`. |
| `gitea_config.garm_token.openbao.path` | `gitea/runner` | KV-v2 path receiving the token and rotation metadata. |
| `gitea_config.oidc.enabled` | `false` | Enables Gitea OpenID Connect auth source configuration. |
| `gitea_config.oidc.name` | `keycloak` | Name of the Gitea auth source. |
| `gitea_config.oidc.discovery_url` | Keycloak well-known URL | OpenID Connect discovery URL. |
| `gitea_config.oidc.scopes` | `openid email profile` | OAuth scopes passed to Gitea. |
| `gitea_config.validation.repo` | `admin-node-validation` | Repository used by restore validation. |
| `gitea_config.validation.issue_title` | `Backup restore sentinel` | Issue title used by restore validation. |
| `gitea_config_url` | `https://{{ service_domains.gitea }}` | Role default for the Gitea API base URL. |

Forge Pages provisioning requires Gitea administrator credentials and an
OpenBao token with read and create access to the dedicated KV-v2 path. Declare
the mount in `openbao_config.secret_engines` first. The Pages service consumes
`client_id` and `client_secret` from that record. For
`https://pages.frantchenco.page`, set the callback to
`https://pages.frantchenco.page/callback`.

The first convergence creates the client and writes the one-time secret using
KV-v2 check-and-set. Subsequent runs verify the client ID, callback and
confidential settings against the stored record. If creation succeeds and the
OpenBao write fails, inspect the Gitea application and OpenBao record before
retrying. Recover by regenerating the application's secret in Gitea and
writing the matching ID and secret to the dedicated record, or remove the
orphaned application if it has no consumers and retry. Existing credentials
are never rotated automatically. Changing the callback requires an explicit
coordinated update of the application and configuration.

The PAT is created with the configured Gitea administrator account and stored
at `homelab/gitea/runner` by default. Its value is in the `token` field;
`token_id`, `rotation_id`, `scopes`, and `username` are stored as metadata.
Convergence keeps the existing token until `rotation_id` changes. On rotation,
the new value is persisted before the previous Gitea token is revoked. Declare
the `homelab` KV-v2 engine in `openbao_config.secret_engines` before enabling
this feature. Restrict access to this path to the GARM service.

When enabled, convergence requests the active instance-wide Actions runner
registration token from Gitea and stores it at
`homelab/gitea/actions/runner` by default. The value is in the `token` field.
Convergence uses Gitea's global
[`POST /api/v1/admin/actions/runners/registration-token`](https://docs.gitea.com/api/1.27/operations/admin-create-runner-registration-token/)
endpoint, so registered runners cover all repositories in the instance. The
token can register multiple runners until it is reset in the admin UI; the next
convergence then updates the OpenBao copy. See the [Gitea runner guide](https://docs.gitea.com/1.27/usage/actions/runner/)
for runner setup. Read the token with:

```bash
bao kv get -mount=homelab -field=token gitea/actions/runner
```

Use that value with the runner registration command to register an
instance-level runner:

```bash
gitea-runner register --no-interactive \
  --instance "https://git.example.com" \
  --token "<registration-token>" \
  --name "<runner-name>"
```

Declare the `homelab` KV-v2 engine in `openbao_config.secret_engines` before
enabling this feature, and grant runner provisioning systems read access to
this path only.
