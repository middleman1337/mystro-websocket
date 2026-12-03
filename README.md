# mystro-websocket

Hardened fork of the community Mythic C2 profile
[`MythicC2Profiles/websocket`](https://github.com/MythicC2Profiles/websocket),
maintained in the `middleman1337` organisation for the MYSTRO platform.

## What this fork changes

| area | upstream | mystro-websocket |
| --- | --- | --- |
| profile framework | python `mythic-container` | the current MythicContainer go API, the same one `mystro-http` uses |
| endpoint | every path upgrades to a websocket | `agent_paths` allowlist, everything else answers 404 with a decoy body |
| user agent | not checked | `allowed_user_agents`, an upgrade with another agent is answered with the decoy |
| message size | unlimited | `max_message_bytes` (4 MiB default) |
| upstream headers | always adds `x-forwarded-*` and `X-forwarded-user-agent` | `forward_client_headers` off by default, no client metadata leaks upstream |
| user agent upstream | client supplied | `user_agent` override for the upstream request |
| binding | `0.0.0.0` | `bind_ip`, the estate runs it on loopback behind the edge |
| profile name | `websocket` | `mystro-websocket` so it can run alongside the upstream profile |
| tasking | poll and push | poll, the estate pushes tasking through the poll channel |

The decoy response reuses the upstream `defaultpage` mechanism, so an operator
can serve a real looking page for every path that is not an agent callback.

## Configuration

`C2_Profiles/mystro-websocket/websocket/c2_code/config.json`:

```json
{
  "instances": [
    {
      "port": 18082,
      "bind_ip": "127.0.0.1",
      "socket_uri": "socket",
      "use_ssl": false,
      "decoy_page": "/Mythic/websocket/c2_code/decoy.html",
      "decoy_status_code": 404,
      "agent_paths": ["/socket"],
      "allowed_user_agents": ["Mozilla/5.0 (Windows NT 6.3; Trident/7.0; rv:11.0) like Gecko"],
      "max_message_bytes": 4194304,
      "forward_client_headers": false,
      "user_agent": "Mozilla/5.0 ...",
      "profile_header": "mystro-websocket"
    }
  ]
}
```

The endpoint the agent opens is the `socket_uri` of the instance, so an agent
built with `ENDPOINT_REPLACE=socket` reaches `/socket` on the profile.  The
edge terminates the tls for that path and forwards the upgrade to the profile
port on loopback.

## Build

The profile image is built in GitHub Actions and pushed to
`ghcr.io/middleman1337/mystro-websocket:latest`.

```bash
docker pull ghcr.io/middleman1337/mystro-websocket:latest
```

## Install into Mythic

Copy `C2_Profiles/mystro-websocket` into `Mythic/InstalledServices/mystro-websocket`,
add a compose service that mounts it at `/Mythic`, sets `RABBITMQ_*` and
`MYTHIC_SERVER_*` variables and serves the profile port on loopback, then
point the Caddy ingress at that port for the agent path.

## Upstream sync

`scripts/sync-upstream.sh` reports the upstream commits that touch the profile
and the files where the hardening overlaps.  The upstream history is kept, the
hardening commits sit on top of it, so upstream releases are merged and not
re-applied by hand.

## Attribution

Upstream project: <https://github.com/MythicC2Profiles/websocket>.
This fork keeps the licence of the upstream project and adds the hardening
listed above.
