# BytePanel

> [!WARNING]
> BytePanel is currently in beta with all releases coming out as pre-release. We highly recommend you use BytePanel in a non production environment.

BytePanel is a installer for a bunch of nodebyte's project all developed under 1 monorepo. The installer installs what you ask for so there is no bloatware inside of your server. 

## Architecture

A [Turborepo](https://turbo.build) monorepo using Bun workspaces:

- `apps/web`: The panel, with Next.js App Router pages, API routes and Prisma
- `apps/bytepay`: Our Billing Panel.
- `apps/installer`: The BytePanel Installer
- `apps/agent`: The BytePanel agent, which runs on server hosts
- `packages/games`: Game recipes, settings and compose generators
- `packages/protocol`: Schemas and constants shared by the panel and the agent

## Quick Start

Prerequisites:

- Bun 1.4.4+
- Node.js 24+

If you would like to know more on the apps on this monorepo, please read their README. 

- [GamePanel README](https://github.com/NodeByteHosting/BytePanel/tree/main/apps/web/README.md)
- [Agent README](https://github.com/NodeByteHosting/BytePanel/tree/main/apps/agent/README.md)
- [Installer README](https://github.com/NodeByteHosting/BytePanel/tree/main/apps/installer/README.md)

## Security

Please report vulnerabilities privately. See `SECURITY.md` for disclosure policy.

- Security contact: security@nodebyte.co.uk
- Community support: https://discord.gg/nodebyte

## Contributing

Read `CONTRIBUTING.md` for contribution workflow and quality expectations.

## License

AGPL-3.0-only.
