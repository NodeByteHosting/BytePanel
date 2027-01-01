import type {
  Product,
  ProductRelease,
  Updates,
} from "../../../packages/protocol/updates";
import { compareVersions } from "../../../packages/protocol/version";
import { MODULES } from "../modules";
import { archiveName, REPO } from "./files";

export interface GithubRelease {
  assets: { name: string }[];
  draft: boolean;
  html_url: string;
  name: string | null;
  prerelease: boolean;
  published_at: string | null;
  tag_name: string;
}

const PRODUCT_FILES: Record<Product, RegExp> = {
  agent: /^bytepanel-agent-v(.+)-linux-x64\.zip$/u,
  bytepay: /^bytepanel-module-bytepay-v(.+)\.tar\.gz$/u,
  panel: /^bytepanel-panel-v(.+)\.zip$/u,
};

interface Candidate {
  prerelease: boolean;
  version: string;
}

const pick = <T extends Candidate>(candidates: T[]) => {
  const sorted = candidates.toSorted((a, b) =>
    compareVersions(b.version, a.version)
  );
  return {
    beta: sorted[0] ?? null,
    stable: sorted.find((c) => !c.prerelease) ?? null,
  };
};

const having = (releases: GithubRelease[], file: RegExp) =>
  releases
    .filter((release) => !release.draft)
    .flatMap((release) => {
      const version = release.assets
        .map((asset) => file.exec(asset.name)?.[1])
        .find(Boolean);
      return version
        ? [{ prerelease: release.prerelease, release, version }]
        : [];
    });

export const buildUpdates = async (
  releases: GithubRelease[],
  commitOf: (tag: string) => Promise<ProductRelease["commit"]>
): Promise<Updates> => {
  const describe = async (
    found: { release: GithubRelease; version: string } | null
  ): Promise<ProductRelease | null> =>
    found && {
      commit: await commitOf(found.release.tag_name),
      name: found.release.name || found.release.tag_name,
      prerelease: found.release.prerelease,
      publishedAt: found.release.published_at,
      tag: found.release.tag_name,
      url: found.release.html_url,
      version: found.version,
    };
  const product = async (id: Product) => {
    const { beta, stable } = pick(having(releases, PRODUCT_FILES[id]));
    return { beta: await describe(beta), stable: await describe(stable) };
  };
  return {
    generatedAt: new Date().toISOString(),
    products: {
      agent: await product("agent"),
      bytepay: await product("bytepay"),
      panel: await product("panel"),
    },
  };
};

export const moduleVersions = (
  releases: GithubRelease[],
  released: Candidate & { module: string }
) => {
  const versions: Record<string, string> = {};
  const missing: string[] = [];
  for (const def of MODULES) {
    const [before = "", after = ""] = archiveName(def.id, "|").split("|");
    const file = new RegExp(
      `^${RegExp.escape(before)}(.+)${RegExp.escape(after)}$`,
      "u"
    );
    const candidates: Candidate[] = having(releases, file);
    if (def.id === released.module) {
      candidates.push(released);
    }
    const { beta, stable } = pick(candidates);
    const chosen = released.prerelease ? beta : (stable ?? beta);
    if (chosen) {
      versions[def.id] = chosen.version;
    } else {
      missing.push(def.id);
    }
  }
  return { missing, versions };
};

const github = async <T>(path: string): Promise<T> => {
  const token = process.env.GH_TOKEN;
  const res = await fetch(`https://api.github.com/repos/${REPO}/${path}`, {
    headers: {
      Accept: "application/vnd.github+json",
      ...(token && { Authorization: `Bearer ${token}` }),
    },
    signal: AbortSignal.timeout(30_000),
  });
  if (!res.ok) {
    throw new Error(`GitHub answered ${res.status} for ${path}`);
  }
  return (await res.json()) as T;
};

export const fetchReleases = async (): Promise<GithubRelease[]> => {
  const all: GithubRelease[] = [];
  for (let page = 1; ; page += 1) {
    const found = await github<GithubRelease[]>(
      `releases?per_page=100&page=${page}`
    );
    all.push(...found);
    if (found.length < 100) {
      return all;
    }
  }
};

export const fetchCommit = async (
  tag: string
): Promise<ProductRelease["commit"]> => {
  const found = await github<{
    commit: { committer?: { date?: string } | null; message: string };
    html_url: string;
    sha: string;
  }>(`commits/${encodeURIComponent(tag)}`);
  return {
    date: found.commit.committer?.date ?? null,
    message: found.commit.message.split("\n")[0] ?? "",
    sha: found.sha,
    url: found.html_url,
  };
};
