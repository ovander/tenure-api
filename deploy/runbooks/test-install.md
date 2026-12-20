# Test install on a shared host

A test install of tenure, for its owner alone and with **fictitious data only**, on a Linux host
that already serves other sites. It sits beside them without touching them:

- its own PostgreSQL 17 cluster, on port 5433;
- a site block imported into the host's Caddyfile;
- sidecars with memory caps, so that when memory runs short they are stopped, not the other
  services;
- an archive kept on the host (RustFS);
- e-mails caught by Mailpit.

This is not the production install. Before go-live with real tenants' data, follow
`first-install.md` on a dedicated host. The decisions to make first are in its step 0.

What a test host gives up, by design:

| Production (`first-install.md`) | This test install | Why |
| --- | --- | --- |
| Dedicated host | Shared with other services | No real tenant data, so isolation matters less |
| Scaleway bucket, object lock in compliance mode | RustFS on the loopback, object lock on | A document issued in a real bucket could not be deleted for 10 years |
| Encrypted database volume, nightly backup | Neither | Fictitious data; delete it all at the end |
| SMTP relay | Mailpit, read through an SSH tunnel | Rent calls never reach a real address |
| Database over TLS | Loopback without TLS (allowed by tenure only on loopback) | Same host |

Requirements: Ubuntu 24.04 or Debian 12+, root, Caddy already serving the host's sites, a
Socrate instance online, a DNS name for tenure. Plan for at least 2 GB of RAM plus 4 GB of swap.
ClamAV alone holds about 1.2 GB of signatures, and the PDF engine about 0.6 GB. On such a host,
PDFs and scans are slow but they work.

Every command runs as root, in one `tmux` session: steps 2 to 4 keep the database passwords in
shell variables, which a dropped SSH connection would lose. `tmux attach -t tenure` gets the
session back. Set your own values once:

```bash
tmux new -s tenure
```

Then, inside it:

```bash
DOMAIN=tenure.example.fr          # the DNS name of the test instance
VERSION=v0.1.40                   # a tenure release that has deploy/test (v0.1.38 or later)
```

## 1. Swap, Docker and the release

```bash
swapon --show | grep -q . || {
  fallocate -l 4G /swapfile && chmod 600 /swapfile && mkswap /swapfile && swapon /swapfile
  echo '/swapfile none swap sw 0 0' >> /etc/fstab
}
apt-get update && apt-get install -y docker.io docker-compose-v2 curl
systemctl enable --now docker
ss -tlnp | grep -E ':(5433|8080|3000|3310|9000|1025|8025) ' || echo "ports free"
```

The first block keeps a swap the host already has. If Docker is already installed from Docker's
own repository (`docker-ce`), keep it and skip `docker.io`. The last line must print
`ports free`; if a port is taken, stop here.

Download the release on the host and check it:

```bash
mkdir -p /root/tenure-$VERSION && cd /root/tenure-$VERSION
for f in SHA256SUMS "tenure-$VERSION-linux-amd64" "tenure-deploy-$VERSION.tar.gz"; do
  curl -fsSLO "https://github.com/ovander/tenure-api/releases/download/$VERSION/$f"
done
sha256sum --check --ignore-missing SHA256SUMS
install -d /opt/tenure/deploy && tar -xzf "tenure-deploy-$VERSION.tar.gz" --strip-components=1 -C /opt/tenure/deploy
ls /opt/tenure/deploy/test/compose.yml
```

## 2. PostgreSQL 17 beside the existing cluster

```bash
apt-get install -y postgresql-common
/usr/share/postgresql-common/pgdg/apt.postgresql.org.sh -y
apt-get install -y postgresql-17
pg_lsclusters
```

`pg_lsclusters` shows the existing cluster unchanged and `17 main 5433 online`. If version 17 did
not get its own cluster, create it with `pg_createcluster 17 main --port 5433 --start`. Then
create the database and the roles, with passwords generated here:

```bash
install -d -m 0750 /etc/tenure
MIGRATE_PW=$(openssl rand -hex 24); API_PW=$(openssl rand -hex 24); JOBS_PW=$(openssl rand -hex 24)
runuser -u postgres -- psql -p 5433 -c 'CREATE DATABASE tenure'
runuser -u postgres -- psql -p 5433 -d tenure -v db=tenure \
  -v migrate_pw="$MIGRATE_PW" -v api_pw="$API_PW" -v jobs_pw="$JOBS_PW" -f /opt/tenure/deploy/sql/roles.sql
```

Steps 2 to 4 run in the same shell: the three passwords are only in its variables until step 4
writes them to `/etc/tenure/tenure.env`. Check them without printing them, and the roles:

```bash
echo ${#MIGRATE_PW} ${#API_PW} ${#JOBS_PW}                 # 48 48 48
runuser -u postgres -- psql -p 5433 -d tenure -c '\du tenure*'
```

The roles are `tenure_api`, `tenure_jobs`, `tenure_migrate`, and `tenure_rls`, which cannot log
in: it only owns the function that the row-level-security policies call.

## 3. Socrate

In Socrate's console:
- register tenure as a **confidential client**, with redirect URI `https://$DOMAIN/bff/callback`;
- check that your account has MFA;
- leave the magic-link page and the extra audiences empty: tenure has no magic link, and an
  extra audience would make its tokens valid for another service;
- allow the scopes `openid email profile`, the ones tenure asks for;
- keep the block of client settings the console gives (issuer, JWKS URL, client id, secret).
  The secret is shown once, at creation.

A separate app for the test instance keeps its secret apart from a development one. Reusing a
development app means adding the test redirect URI to it.

## 4. The configuration and the sidecars

```bash
useradd --system --no-create-home --shell /usr/sbin/nologin tenure
```

The secrets of the sidecars:

```bash
cat > /etc/tenure/test.env <<EOF
RUSTFS_ACCESS_KEY=tenure-test
RUSTFS_SECRET_KEY=$(openssl rand -hex 24)
EOF
chmod 0640 /etc/tenure/test.env
```

Fill in `/etc/tenure/tenure.env`. The values that differ from `tenure.env.example` come first:

```bash
. /etc/tenure/test.env
cat > /etc/tenure/tenure.env <<EOF
TENURE_HTTP_ADDR=127.0.0.1:8080
TENURE_PUBLIC_URL=https://$DOMAIN
TENURE_TRUSTED_PROXIES=127.0.0.1/32
TENURE_LOG_LEVEL=info
TENURE_DB_URL=postgres://tenure_api:$API_PW@127.0.0.1:5433/tenure?sslmode=disable
TENURE_JOBS_DB_URL=postgres://tenure_jobs:$JOBS_PW@127.0.0.1:5433/tenure?sslmode=disable
TENURE_MIGRATE_DB_URL=postgres://tenure_migrate:$MIGRATE_PW@127.0.0.1:5433/tenure?sslmode=disable
TENURE_SESSION_KEY=$(openssl rand -base64 32)
TENURE_STEP_UP_MAX_AGE=5m
TENURE_S3_ENDPOINT=127.0.0.1:9000
TENURE_S3_INSECURE=true
TENURE_S3_REGION=us-east-1
TENURE_S3_BUCKET=tenure-test
TENURE_S3_ACCESS_KEY=$RUSTFS_ACCESS_KEY
TENURE_S3_SECRET_KEY=$RUSTFS_SECRET_KEY
TENURE_PDF_ENGINE_URL=http://127.0.0.1:3000
TENURE_CLAMAV_ADDR=127.0.0.1:3310
TENURE_SMTP_ADDR=127.0.0.1:1025
TENURE_SMTP_FROM=no-reply@$DOMAIN
TENURE_SOCRATE_ADMIN_ROLE=tenure-admin
EOF
chown root:tenure /etc/tenure/tenure.env && chmod 0640 /etc/tenure/tenure.env
```

Then add Socrate's block to the end of `/etc/tenure/tenure.env`, as the console gives it:
`SOCRATE_ISSUER`, `SOCRATE_JWKS_URL`, `SOCRATE_CLIENT_ID`, `SOCRATE_CLIENT_SECRET` (uncomment it
and set the value kept at creation). Use an editor, not the shell history. tenure ignores the
console's `SOCRATE_BASE_URL`, `SOCRATE_ADMIN_BASE_URL` and `SOCRATE_APP_ID`.

Check the file without printing a secret: each key has a length (44, 11 and 48), the client
secret is set, and the host reaches Socrate.

```bash
awk -F= '/KEY=/{print $1, length(substr($0, index($0,"=")+1))}' /etc/tenure/tenure.env
grep '^SOCRATE_' /etc/tenure/tenure.env | sed -E 's/(SECRET)=(.+)/\1=*** (set)/'
. <(grep '^SOCRATE_ISSUER=' /etc/tenure/tenure.env) && curl -fsS "$SOCRATE_ISSUER/.well-known/openid-configuration" >/dev/null && echo "Socrate reachable"
```

Start the sidecars and create the archive bucket:

```bash
cd /opt/tenure/deploy/test
docker compose up -d
docker compose --profile init run --rm archive-init
docker compose ps
```

ClamAV takes several minutes to load its signatures. Wait until `docker compose ps` shows it
`healthy`; RustFS has no health check and shows `Up`. Check that the bucket has object lock:

```bash
docker compose --profile init run --rm --entrypoint sh archive-init -c 'AWS_ACCESS_KEY_ID=$RUSTFS_ACCESS_KEY AWS_SECRET_ACCESS_KEY=$RUSTFS_SECRET_KEY AWS_DEFAULT_REGION=us-east-1 aws --endpoint-url http://127.0.0.1:9000 s3api get-object-lock-configuration --bucket tenure-test'
```

It prints `"ObjectLockEnabled": "Enabled"`.

## 5. tenure as a service

The sidecars unit of production starts `sidecars.compose.yml`. Install it with an override that
starts the test compose instead, then install tenure:

```bash
cp /opt/tenure/deploy/systemd/tenure-sidecars.service /opt/tenure/deploy/systemd/tenure.service /etc/systemd/system/
mkdir -p /etc/systemd/system/tenure-sidecars.service.d
cat > /etc/systemd/system/tenure-sidecars.service.d/test.conf <<'EOF'
[Service]
WorkingDirectory=/opt/tenure/deploy/test
ExecStart=
ExecStart=/usr/bin/docker compose -f compose.yml up -d --wait
ExecStop=
ExecStop=/usr/bin/docker compose -f compose.yml down
EOF
mkdir -p /etc/systemd/system/tenure.service.d
cat > /etc/systemd/system/tenure.service.d/test.conf <<'EOF'
[Unit]
After=postgresql@17-main.service
EOF
systemctl daemon-reload && systemctl enable --now tenure-sidecars
systemctl is-active tenure-sidecars
```

The last line prints `active`. `deploy.sh` needs the units installed above: it applies the
migrations, starts tenure and waits for `/readyz`.

```bash
cd /root/tenure-$VERSION && /opt/tenure/deploy/deploy.sh "$VERSION" .
systemctl enable tenure
curl -fsS http://127.0.0.1:8080/readyz; echo
```

It ends with `deploy: <version> ready`, and the journal's `listening` line names the version,
the schema and the web bundle. If it fails, read `journalctl -u tenure -n 50`: tenure names any
setting it refuses.

## 6. Caddy

Add the tenure site to the existing Caddy, leaving its other sites as they are. The site's
access log is created first, owned by `caddy`: `caddy validate`, run as root, would otherwise
create it owned by root, and the reload would fail with `permission denied` (the old
configuration keeps serving).

```bash
cp /etc/caddy/Caddyfile /etc/caddy/Caddyfile.bak-before-tenure
install -o caddy -g caddy -m 0640 /dev/null /var/log/caddy/tenure.access.log
sed "s/TENURE_DOMAIN/$DOMAIN/" /opt/tenure/deploy/test/tenure.caddy > /etc/caddy/tenure.caddy
grep -q 'import /etc/caddy/tenure.caddy' /etc/caddy/Caddyfile || echo 'import /etc/caddy/tenure.caddy' >> /etc/caddy/Caddyfile
caddy validate --config /etc/caddy/Caddyfile && systemctl reload caddy
```

If the validation or the reload fails, put the Caddyfile back
(`cp /etc/caddy/Caddyfile.bak-before-tenure /etc/caddy/Caddyfile`) and read
`journalctl -u caddy -n 30`. If Caddy runs in a container rather than as a host service, it
cannot reach tenure on the host's loopback: this runbook does not cover that case.

With the DNS record of `$DOMAIN` pointing at the host, Caddy gets the certificate on the first
request.

Check that the instance answers without a session:
- `curl -fsS https://$DOMAIN/readyz` succeeds;
- `curl -sI https://$DOMAIN/api/v1/me` returns 401.

## 7. First login and a test run

1. Open `https://$DOMAIN`; follow the server side with `journalctl -u tenure -f`. You are redirected to Socrate and asked for MFA. Complete your profile.
2. Enter a fictitious asset, tenant and lease, then issue a rent call.
3. Read the e-mails through a tunnel: run `ssh -p <ssh port> -L 8025:127.0.0.1:8025 <host>` from
   your machine, then open `http://127.0.0.1:8025`.
4. Upload a PDF; it is scanned and archived.
5. Open a document (« Voir », a photo) through a tunnel: the signed links point at RustFS on
   the host's loopback (`TENURE_S3_ENDPOINT=127.0.0.1:9000`), which your browser reads as your
   own machine. Run `ssh -p <ssh port> -L 9000:127.0.0.1:9000 <host>` from your machine, then
   click « Voir » again (a link lasts 10 minutes). Both tunnels fit in one command:
   `ssh -p <ssh port> -L 8025:127.0.0.1:8025 -L 9000:127.0.0.1:9000 <host>`.
   Step 8 removes the need for the second tunnel.

## 8. Documents without a tunnel (optional)

tenure signs each link for the archive's endpoint, so with RustFS on the loopback a link opens
only through a tunnel. To open documents and photos straight from the browser, serve RustFS over
HTTPS on its own host name through the host's Caddy, and give that name to tenure. tenure then
signs its links for it and adds it to the web app's CSP as an image source; nothing else changes.

What this exposes: the archive's S3 API answers on the Internet, but only on the bucket's paths,
and every request needs the keys or a signed link, which lasts 10 minutes and opens one object,
as a link to the production bucket does. The objects keep their lock.

Choose the name and create its DNS record (an A record pointing at the host, like `$DOMAIN`):

```bash
ARCHIVE_DOMAIN=archive-tenure.example.fr   # the archive's host name
```

Add its site to Caddy, then check that only the bucket answers (404 outside it, 403 without a
signature):

```bash
sed "s/ARCHIVE_DOMAIN/$ARCHIVE_DOMAIN/" /opt/tenure/deploy/test/archive.caddy > /etc/caddy/tenure-archive.caddy
grep -q 'import /etc/caddy/tenure-archive.caddy' /etc/caddy/Caddyfile || echo 'import /etc/caddy/tenure-archive.caddy' >> /etc/caddy/Caddyfile
caddy validate --config /etc/caddy/Caddyfile && systemctl reload caddy
curl -s -o /dev/null -w '%{http_code}\n' https://$ARCHIVE_DOMAIN/              # 404
curl -s -o /dev/null -w '%{http_code}\n' https://$ARCHIVE_DOMAIN/tenure-test/x  # 403
```

Point tenure at it. The endpoint is now reached over TLS, so `TENURE_S3_INSECURE` goes:

```bash
sed -i -e "s/^TENURE_S3_ENDPOINT=.*/TENURE_S3_ENDPOINT=$ARCHIVE_DOMAIN/" -e '/^TENURE_S3_INSECURE=/d' /etc/tenure/tenure.env
systemctl restart tenure
curl -fsS http://127.0.0.1:8080/readyz; echo
curl -s -D - -o /dev/null https://$DOMAIN/ | grep -i content-security-policy | grep -o "img-src[^;]*"
```

`/readyz` is ready (tenure reached the bucket through Caddy and found its object lock), and the
`img-src` line names `https://$ARCHIVE_DOMAIN`. Open a document's « Voir » without a tunnel: the
PDF opens. To go back, restore `TENURE_S3_ENDPOINT=127.0.0.1:9000` and
`TENURE_S3_INSECURE=true`, restart tenure, and remove the import line and
`/etc/caddy/tenure-archive.caddy`.

## Reset the test data

To start again from an empty instance while keeping the install (configuration, roles and their
passwords, Caddy, the sidecars, the Socrate client), reset the database **and** the archive, in
the same go. The archive keeps every chain's daily audit head under object lock; the weekly
`audit.verify` checks them against the database. A head left from the old database fails the
check (`stored head … does not match the chain`), and a head row whose object is gone fails it
too, so resetting only one of them makes the next run partial or failed.

```bash
systemctl stop tenure
runuser -u postgres -- psql -p 5433 -c 'DROP DATABASE tenure WITH (FORCE)' -c 'CREATE DATABASE tenure'
runuser -u postgres -- psql -p 5433 -d tenure -v ON_ERROR_STOP=1 \
  -c 'GRANT CONNECT ON DATABASE tenure TO tenure_migrate, tenure_api, tenure_jobs' \
  -c 'GRANT CREATE ON DATABASE tenure TO tenure_migrate' \
  -c 'ALTER SCHEMA public OWNER TO tenure_migrate' -c 'REVOKE CREATE ON SCHEMA public FROM PUBLIC'
```

The roles live in the cluster and survive the drop; the grants above are those `roles.sql` gives
the database. Then the archive: object lock forbids deleting a document, so the volume itself is
removed. Its name is the compose project's, `tenure-test`, followed by `_archive-data`; check it
before removing it:

```bash
cd /opt/tenure/deploy/test
docker volume ls --format '{{.Name}}' | grep archive    # tenure-test_archive-data
docker compose rm -sf archive && docker volume rm tenure-test_archive-data
docker compose up -d archive && sleep 5 && docker compose --profile init run --rm archive-init
docker compose restart mailpit
```

Check the object lock as in step 4, then apply the migrations and start tenure with the release
already unpacked:

```bash
cd /root/tenure-$VERSION && /opt/tenure/deploy/deploy.sh "$VERSION" .
```

The `listening` line shows the schema again. The first login creates a new profile (step 7).

## Remove the test install

```bash
systemctl disable --now tenure tenure-sidecars
(cd /opt/tenure/deploy/test && docker compose down -v)
pg_dropcluster 17 main --stop
rm -rf /opt/tenure /etc/tenure /etc/caddy/tenure.caddy /etc/caddy/tenure-archive.caddy /etc/systemd/system/tenure*
sed -i -e '\#import /etc/caddy/tenure.caddy#d' -e '\#import /etc/caddy/tenure-archive.caddy#d' /etc/caddy/Caddyfile && systemctl reload caddy
systemctl daemon-reload && userdel tenure
```

The swap file and Docker stay. Remove them only if nothing else uses them.
