const VERSION = /^v?\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/u;

export const isVersion = (version: string) => VERSION.test(version.trim());

const parse = (version: string) => {
  const clean = version.trim().replace(/^v/u, "");
  const dash = clean.indexOf("-");
  const core = dash === -1 ? clean : clean.slice(0, dash);
  const nums = core.split(".").map((n) => Math.trunc(Number(n)) || 0);
  return { nums, pre: dash === -1 ? undefined : clean.slice(dash + 1) };
};

const comparePre = (a: string | undefined, b: string | undefined) => {
  if (a === b) {
    return 0;
  }
  if (a === undefined) {
    return 1;
  }
  if (b === undefined) {
    return -1;
  }
  return a.localeCompare(b, "en", { numeric: true });
};

export const compareVersions = (a: string, b: string) => {
  const pa = parse(a);
  const pb = parse(b);
  for (let i = 0; i < 3; i += 1) {
    const diff = (pa.nums[i] ?? 0) - (pb.nums[i] ?? 0);
    if (diff !== 0) {
      return Math.sign(diff);
    }
  }
  return Math.sign(comparePre(pa.pre, pb.pre));
};
