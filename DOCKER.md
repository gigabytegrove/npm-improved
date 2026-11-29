# Docker installation

NPM Improved includes production-ready Docker Compose definitions in the repository root.

> NPM Improved v1.1.0 publishes official stable multi-architecture images and includes the built-in **Settings → Update** manager. The Docker installer remains supported for first installation and recovery.

## Requirements

- Docker Engine 24 or newer
- Docker Compose v2
- TCP ports 80 and 443, loopback TCP port 3000, and management port 81 (configurable)
- Linux host networking and `NET_ADMIN` for the integrated firewall

## Quick start: SQLite

Use the precompiled Docker image and canonical installation instructions in the [README](README.md#quick-start-with-docker). A source build is not required.

## Port conflicts

NPMi uses host networking. Ports 80 and 443 are the public proxy listeners and 3000 is the local backend listener. The management listener defaults to 81 and can be changed using `ADMIN_PORT`. Restrict management access to trusted networks.

The optional fresh-install script checks occupied ports and never stops another service. Use `--auto-ports` to select an available management port. HTTP and HTTPS are not silently remapped.

## Change databases from the UI

NPM Improved can switch its active database after installation from **Settings → Database & Storage**.

The wizard can:

- copy SQLite to MySQL/MariaDB;
- copy MySQL/MariaDB back to SQLite;
- join an existing shared NPM Improved MySQL database;
- test the destination before switching;
- preserve the original source database if the migration fails.

Selections made in the UI are stored in `/data/database-config.json` and take precedence over the container's DB environment variables until **Use deployment database settings** is selected.

For multi-server Shared MySQL deployments, all nodes must use the same NPM Improved version and must also share or replicate certificate/custom assets. See [Database & Shared MySQL](docs/src/guide/database.md).

## MariaDB / MySQL and PostgreSQL

For a fresh installation from the release checkout, run one of these commands:

```bash
sudo ./scripts/install-docker mysql
# Or, for PostgreSQL:
sudo ./scripts/install-docker postgres
```

Both use the precompiled application image. The installer creates unique database passwords in the private `/opt/npm-improved/.env` file. Optional database services are separate from NPMi itself; no extra updater or firewall service is installed. A previously provisioned external database can be used through the existing deployment configuration and database settings.

## Persistent data

The application stores persistent state in:

```text
./data          -> /data
./letsencrypt   -> /etc/letsencrypt
```

Database-backed deployments also use:

```text
./mariadb       -> /var/lib/mysql
./postgres      -> /var/lib/postgresql/data
```

Do not delete these directories during upgrades.

## Configuration

The management listener is controlled through `.env`:

```dotenv
ADMIN_PORT=81
```

HTTP and HTTPS use host ports 80 and 443.

Optional first-user bootstrap:

```dotenv
INITIAL_ADMIN_EMAIL=admin@example.com
INITIAL_ADMIN_PASSWORD=replace-with-a-strong-password
```

Leave both values blank to use the interactive first-user setup.

## Automated encrypted backups

Scheduled encrypted backups can be enabled in `.env`:

```dotenv
NPM_BACKUP_PASSPHRASE=replace-with-a-passphrase-of-at-least-12-characters
NPM_BACKUP_SCOPE=disaster-recovery
NPM_BACKUP_INTERVAL_HOURS=24
NPM_BACKUP_RETENTION=7
```

Backups are retained under `/data/backups`. Copy disaster-recovery backups off the Docker host as part of your normal backup process.

## Updating

NPM Improved v1.8.4 supports both native-host and embedded updates. Existing native-host installations retain their existing project and verified host updater until a later managed transition. Fresh embedded deployments use `/opt/npm-improved`, the Docker socket, host networking and persistent bind mounts.

Use **Settings → Update** for release updates, reinstall, restart and rollback. Update NPMX nodes sequentially and check each node's health before moving to the next.

Existing legacy installations use Settings → Update. The v1.8.4 bridge is accepted by the existing v1.8.2 updater and refreshes the native updater automatically from the verified release bundle. No manual migration is required for this release.

### CLI recovery

Use the embedded update/recovery controls for an existing installation. The fresh installer refuses to replace existing data, and no source rebuild is required.

## Logs and status

```bash
docker compose ps
docker compose logs -f app
```

For the database variants, add the matching Compose file to the command.

The application container includes a healthcheck and the independent control-plane health endpoint remains available at:

```text
http://<host>:81/__npm_improved/health
```

## Stopping

SQLite:

```bash
docker compose down
```

MariaDB:

```bash
docker compose -f compose.mysql.yaml down
```

PostgreSQL:

```bash
docker compose -f compose.postgres.yaml down
```

`docker compose down` does not remove the bind-mounted persistent directories shown above.
