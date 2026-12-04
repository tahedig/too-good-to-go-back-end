# Staging backend deployment

GitHub Actions validates the Docker build on pull requests. A successful push
to `main` publishes `main` and `main-<commit-sha>` to GHCR. The staging
server polls the moving tag, verifies the matching immutable tag, and deploys
only when the embedded commit SHA changes.

The server directory is `/home/fpna/apps/backend`. Install:

- `compose.staging.yaml` as `compose.template.yaml`
- `deploy-staging.sh`
- `poll-staging-image.sh`
- a mode `0600` `.env` based on `staging.env.example`

Install the service and timer in `/etc/systemd/system` and enable only the
timer. The API is published on `127.0.0.1:8081`; the frontend reaches it as
`api:8080` over the external `staging-app` Docker network.

Each deployment starts or verifies PostgreSQL and Redis, creates a PostgreSQL
custom-format backup, applies the migrations bundled in the exact API image,
starts the new API, and verifies `/health` both inside the container and from
the host. Only the newest five pre-deployment backups are retained in
`/home/fpna/apps/backend/backups`.

Migration rollback is deliberately not automatic. New migrations must be
backward-compatible with the previous API image. If the new API fails health
checks, the script restores the previous API image but leaves the forward
database migration in place. A failed migration leaves the old API running and
requires inspection before another deployment.

The server needs a read-only GHCR token in `/home/fpna/.docker/config.json`.
Secrets stay in the server `.env`; they are never passed through GitHub Actions
or committed to the repository.

## Public HTTPS endpoint with host Nginx

Point the API domain's DNS record at the staging host. Install Nginx on the
host, place `nginx/staging.conf` in its enabled configuration directory (for
example, `/etc/nginx/conf.d/tgtg-backend.conf`), and replace `api.example.com`
with the API domain. If a virtual host already serves that domain, incorporate
the proxy settings into that virtual host. Keep `BACKEND_BIND=127.0.0.1` and
match `proxy_pass` to `BACKEND_PORT` if you changed the port from `8081`.

Check and reload Nginx, then enable TLS for the domain with your certificate
manager (for example, `sudo certbot --nginx -d api.example.com` when Certbot
and its Nginx plugin are installed).

```bash
sudo nginx -t && sudo systemctl reload nginx
curl -fsS https://api.example.com/health
```

For IP-based limits, identify the source address seen by the API before it
trusts forwarded headers. When `TRUSTED_PROXIES` is empty, the API's request log
reports that address as `client_ip`. Send a request through Nginx and use its
`X-Request-ID` response header to find the corresponding log entry in
`docker logs staging-backend-api`. Add only that proxy IP to `TRUSTED_PROXIES`
in the server `.env`. For browser requests from a separate frontend origin,
include its HTTPS origin in `CORS_ALLOWED_ORIGINS`. For media uploads above the
API's 1 MiB default, set `HTTP_MAX_BODY_BYTES=10485760` to match this Nginx
configuration. Apply changed environment settings by recreating the API:

```bash
cd /home/fpna/apps/backend
docker compose --env-file .env -f compose.yaml up -d --no-deps --force-recreate api
```

Repeat the HTTPS health check and confirm that requests from an external client
now show the client's address in the API log.
