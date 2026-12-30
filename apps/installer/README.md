# BytePanel installer

A web page that installs BytePanel's modules on a server, and changes them later. It only downloads the files for the modules you choose.

| Module | Source | Database |
|---|---|---|
| GamePanel | [`apps/web`](../web) | PostgreSQL |
| BytePay | [`apps/bytepay`](../bytepay) | MariaDB |

The [agent](../agent) isn't a module. It runs on game nodes and has its own install.

## Install

On a Linux server, as root:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/NodeByteHosting/BytePanel/main/install-scripts/install.sh)
```

Add `--beta` to include pre-releases. The script offers to install Docker if it's missing, then prints a link. Open it to choose modules, addresses, databases and settings.

The page is served over plain HTTP on port 8090, so passwords you enter aren't encrypted on the way to the server. On a network you don't trust, use one of these instead:

- `bytepanel --local` with an SSH tunnel: run `ssh -L 8090:127.0.0.1:8090 your-server`, then open the link.
- `bytepanel --https`, which makes a certificate on the spot (needs `openssl`). Your browser warns about it; the terminal shows the fingerprint to compare.

This only affects the installer page. The modules still get HTTPS.

### From a branch

For development, `--branch` installs the latest commit of a branch instead of a release:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/NodeByteHosting/BytePanel/main/install-scripts/install.sh) --branch my-branch
```

This doesn't need a release: the installer is built from the branch too, in a temporary container. Afterwards `bytepanel` stays on that branch and offers its latest commit. Run the command above again when the installer or its module definitions changed, or run the install script without `--branch` to go back to releases. Going back doesn't undo database migrations, so don't use it with data you care about.

Branches aren't prebuilt, so the server needs about 4 GB of memory and swap together.

## Change your mind later

Run `bytepanel` on the server. You can:

- **Add** a module, or change any setting.
- **Remove** a module and keep its data. Choosing it again brings it back as it was.
- **Remove and delete** a module, including its database and uploads. An external database is never touched.
- **Update** by running the install script again. Each module has its own version, and moves to the one that installer was released with. A module is never moved to an older version. Back up first.

A module's database choice is fixed once it holds data, because the installer doesn't move data between databases.

## Databases

Each module can use:

- **Its own server**, which the installer runs. You can choose the database name, username and password. Only the password can change later.
- **The same server as another module**, with a separate database and login. Both modules need the same database system, so GamePanel and BytePay can't share one.
- **A database you already have**. For one on the same machine, use the host `host.docker.internal`.

## What it puts on the server

Everything is in `/opt/bytepanel`, readable only by root:

| Path | Contents |
|---|---|
| `modules/<id>/` | The module's files. Replaced on every update. |
| `env/*.env` | One env file per service. Variables you add are kept; to apply them run `docker compose up -d` in `/opt/bytepanel`. |
| `compose.yaml` | Generated. Put your own changes in `compose.override.yaml`. |
| `state.json` | Your choices and the generated secrets. Back this up with your databases: BytePay can't read its encrypted data without its key. |

Data is in Docker volumes named `bytepanel_*`.

## Add a module

1. Put the product in this repository, with a `Dockerfile` for each service.
2. Copy a definition in [`modules/`](modules) and describe its files, addresses, settings, env files and services. [`types.ts`](modules/types.ts) explains each field.
3. Set `releaseTag`, the prefix of its release tags, and add it to the release workflow. To give it update checks, also add it to `packages/protocol/updates.ts` and `src/releases.ts`.
4. If it has a Next.js app, list it in `nextApps` and let its `Dockerfile` use the `prebuilt` folder, as the others do. Releases ship these apps already built, because building them needs more memory than many servers have.
5. Add it to the list in [`modules/index.ts`](modules/index.ts).

The page, env files and tests pick it up from there. To connect it to another module, use `ctx.module("<id>")`, as GamePanel and BytePay do.

## Develop

```bash
bun run dev      # http://127.0.0.1:8090, using this checkout and apps/installer/.dev
bun run types
bun test
bun run build    # Linux binaries in dist/
bun run smoke    # Opens the built x64 binary in Chrome and checks the page draws
bun run pack bytepay out 1.2.0   # Build the module's Next.js app first
```

## Releases and update checks

The release workflow releases GamePanel (`panel-v*`), BytePay (`bytepay-v*`) and the agent (`agent-v*`) separately. Each GamePanel or BytePay release includes an installer with that version and the newest release of the other module. Until both have been released, there is no installer.

Installed products check `https://nodebytehosting.github.io/BytePanel/updates/v1.json`, which lists the newest stable and pre-release version of each product. The `updates-api` workflow publishes it after every release and once a day. It needs **Settings > Pages > Source** set to **GitHub Actions**. Set `UPDATE_CHECK_URL` to use another address.
