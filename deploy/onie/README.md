# ONIE deployment

**English** | [简体中文](README.zh-CN.md)

The install script expects a Linux amd64 `deskpeer-server` binary at `/tmp/deskpeer-server` and this directory copied beside it.

```sh
scp dist/deskpeer-server-linux-amd64 root@ONIE:/tmp/deskpeer-server
scp -r deploy/onie root@ONIE:/tmp/deskpeer-onie
scp .cloudflare-token root@ONIE:/root/.cloudflare-token
ssh ONIE 'DESKPEER_CLOUDFLARE_API_TOKEN_FILE=/root/.cloudflare-token bash /tmp/deskpeer-onie/install.sh'
```

Create the token file locally with mode `0600`; the token needs only `Zone:DNS:Edit`. Do not put it in git.

The script:

- installs coturn, certbot, and the Cloudflare DNS plugin;
- creates the `deskpeer` system user and `/var/lib/deskpeer`;
- installs `deskpeer-server` and its systemd unit;
- generates a TURN shared secret in `/etc/deskpeer/turn.secret`;
- writes `/etc/deskpeer/server.env` and `/etc/turnserver.conf` with mode `0640`;
- opens only the DeskPeer TCP/UDP ports;
- requests one SAN certificate with Cloudflare DNS-01 and installs a renewal deploy hook;
- starts coturn and deskpeer-server.

Cloudflare DNS must stay DNS-only. Do not enable the orange-cloud proxy for these hostnames. The script does not create a default account. Self-registration is open by default, so users can create accounts in the client. To disable it, set `DESKPEER_REGISTRATION_OPEN=0` in `/etc/deskpeer/server.env` and restart `deskpeer-server`; `deskpeer-server admin create-user` remains available for pre-provisioned accounts. The server applies per-IP limits to login and registration, rejects known disposable email domains during registration, rejects malformed or oversized credentials before password hashing or database lookup, and stores passwords only as Argon2id hashes.
ONIE also runs a Portspoof guard that redirects unapproved TCP ports to `4444`. The installer adds `8443`, `3478`, and `5349` to `/etc/portspoof/firewall.json` and reapplies that rule; without this, public requests receive a fake Apache banner instead of the DeskPeer TLS service.
The issued certificate and the Cloudflare credentials are stored on the server only:

- `/etc/deskpeer/tls/` for `deskpeer-server`
- `/etc/coturn/certs/` for coturn
- `/etc/letsencrypt/cloudflare.ini` (0600) for certbot renewal

`certbot renew --dry-run --cert-name signal.syngnat.top` verifies the DNS-01 renewal path.

## TURN allocation quota

`/etc/turnserver.conf` uses `user-quota=4` and `total-quota=40`. `/api/v1/ice` issues a unique username per request:

```text
<expiry>:<user_id>:<random-nonce>
```

Without the nonce both peers share one TURN username; Pion can exhaust the per-user allocation quota and the answerer receives `486 Allocation Quota Reached`. Keep the nonce when changing the TURN credential format.

The binary being installed must be Linux amd64. Building with the default Windows `GOOS` produces `Exec format error` and takes the control plane down:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o dist/deskpeer-server-linux-amd64 ./cmd/deskpeer-server
```
