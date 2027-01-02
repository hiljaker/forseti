# Deploy home server (`tabebuya`)

Stack self-hosted di server Ubuntu rumah (`ssh tabebuya`). Akses publik lewat
**Cloudflare Tunnel** (outbound-only, tanpa buka port). Domain: `hzr.web.id`
(Cloudflare). Tailscale hanya untuk jalur privat CI/ops, bukan trafik pengguna.

## Topologi

```text
internet
  └─ https://forsetti.hzr.web.id  (Cloudflare edge, HTTPS otomatis)
       └─ Cloudflare Tunnel "tabebuya" (container cloudflared, network backend)
            └─ Caddy :8088 (routing berdasarkan Host)
                 ├─ /v1/*, /healthz, /readyz → forsetti-api:8080 (API + embedded worker)
                 └─ lainnya                   → forsetti-web:3000 (Next.js standalone)
Postgres 18: container `postgres` di `/opt/stacks/postgres` (network `backend`)
RabbitMQ: container `forsetti-rabbitmq` (volume `forsetti-rabbitmq-data`)
Object storage: Cloudflare R2 (presigned upload dari browser)
```

`/metrics` sengaja tidak diekspos. Cookie sesi produksi `Secure; SameSite=Lax`,
akses pengguna wajib lewat HTTPS (Cloudflare sudah HTTPS).

## File di server

```text
/opt/stacks/forsetti/
  compose.yaml        # disalin dari deploy/home-server/app/compose.yaml
  .env                # secret, chmod 600, tidak di-commit
  src/                # checkout repo ini
/opt/stacks/caddy/
  Caddyfile           # block host forsetti.hzr.web.id
/opt/stacks/cloudflared/
  .env                # TUNNEL_TOKEN (secret, chmod 600)
```

## Setup sekali

1. Buat role + database di container `postgres` bersama, lalu aktifkan extension
   yang dibutuhkan migration:

   ```bash
   docker exec postgres psql -U postgres \
     -c "CREATE ROLE forsetti LOGIN PASSWORD '<password>';" \
     -c "CREATE DATABASE forsetti OWNER forsetti;"
   docker exec postgres psql -U postgres -d forsetti \
     -c "CREATE EXTENSION IF NOT EXISTS citext;" \
     -c "CREATE EXTENSION IF NOT EXISTS btree_gist;"
   ```

2. Clone repo dan isi `.env`:

   ```bash
   sudo mkdir -p /opt/stacks/forsetti
   sudo chown "$USER":"$USER" /opt/stacks/forsetti
   git clone https://github.com/hiljaker/forsetti.git /opt/stacks/forsetti/src
   cp /opt/stacks/forsetti/src/deploy/home-server/app/.env.example /opt/stacks/forsetti/.env
   chmod 600 /opt/stacks/forsetti/.env
   ```

   Isi `DATABASE_URL`/`MIGRATE_DATABASE_URL`, `RABBITMQ_DEFAULT_PASS`,
   `WEBHOOK_SECRET_ALPHA/BETA` (minimal 32 karakter), serta kredensial R2
   (`S3_*`). `RABBITMQ_URL` dirakit otomatis oleh compose dari
   `RABBITMQ_DEFAULT_USER/PASS`.

3. Tambah block host di `/opt/stacks/caddy/Caddyfile`:

   ```caddyfile
   http://forsetti.hzr.web.id:8088 {
       encode zstd gzip

       header {
           Strict-Transport-Security "max-age=31536000; includeSubDomains"
           X-Content-Type-Options "nosniff"
           X-Frame-Options "DENY"
           Referrer-Policy "strict-origin-when-cross-origin"
       }

       handle /v1/* {
           reverse_proxy forsetti-api:8080
       }

       handle /healthz {
           reverse_proxy forsetti-api:8080
       }

       handle /readyz {
           reverse_proxy forsetti-api:8080
       }

       # /api/proxy/* ditangani Next.js (same-origin proxy ke API).
       handle {
           reverse_proxy forsetti-web:3000
       }
   }
   ```

   Validasi lalu reload Caddy tanpa memutus koneksi lain:

   ```bash
   cd /opt/stacks/caddy
   docker exec caddy caddy validate --config /etc/caddy/Caddyfile
   docker exec caddy caddy reload --config /etc/caddy/Caddyfile
   ```

4. Cloudflare Zero Trust: Tunnels → `tabebuya` → Add route → Published
   application, subdomain `forsetti`, domain `hzr.web.id`, service
   `http://caddy:8088`. Caddy yang membedakan app berdasarkan header `Host`.
   Cloudflare membuat CNAME proxied ke tunnel.

5. R2 bucket: izinkan CORS untuk origin `https://forsetti.hzr.web.id` (method
   `GET, HEAD, PUT, POST`, header minimal `Content-Type`) agar upload presigned
   dari browser berfungsi.

6. Jalankan deploy:

   ```bash
   /opt/stacks/forsetti/src/deploy/home-server/deploy.sh
   ```

   `deploy.sh` sync ke `origin/main`, menyalin compose, build image, lalu
   `docker compose up -d --wait`. Service `forsetti-migrate` berjalan lebih dulu
   dan exit 0 sebelum API start.

## Deploy otomatis

`.github/workflows/deploy.yml` berjalan setelah workflow `CI` sukses untuk push
ke `main` (atau `workflow_dispatch`):

1. GitHub-hosted runner join tailnet memakai OAuth client Tailscale
   (`TS_OAUTH_CLIENT_ID`, `TS_OAUTH_SECRET`, tag `tag:ci`).
2. SSH ke `TS_SERVER_IP` (IP Tailscale server) memakai `TS_DEPLOY_SSH_KEY`.
3. `~/.ssh/authorized_keys` server membatasi key itu dengan forced command
   `deploy/home-server/deploy.sh` (tanpa shell/PTY/forwarding).
4. `deploy.sh` sync ke `origin/main`, build image, migrasi, lalu `up -d --wait`.

Secret/variable GitHub yang dibutuhkan:

- `TS_OAUTH_CLIENT_ID`, `TS_OAUTH_SECRET` — OAuth client Tailscale dengan scope
  Auth Keys write dan tag `tag:ci`.
- `TS_DEPLOY_SSH_KEY` — private key deploy; public key di
  `~/.ssh/authorized_keys` server dengan forced command ke
  `/opt/stacks/forsetti/src/deploy/home-server/deploy.sh`.
- variable `TS_SERVER_IP` — IP Tailscale `tabebuya` (`100.104.189.36`).

## Deploy manual

```bash
/opt/stacks/forsetti/src/deploy/home-server/deploy.sh
```

## Operasi

```bash
cd /opt/stacks/forsetti
docker compose ps
docker compose logs -f forsetti-api forsetti-web
docker compose logs forsetti-migrate
docker compose restart forsetti-web
docker exec forsetti-api wget -qO- http://127.0.0.1:8080/readyz
```

Verifikasi publik:

```bash
curl -sS https://forsetti.hzr.web.id/healthz
curl -sS https://forsetti.hzr.web.id/readyz
curl -sSi https://forsetti.hzr.web.id/login | head
```
