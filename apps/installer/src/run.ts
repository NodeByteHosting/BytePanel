export type Log = (line: string) => void;

export interface RunOptions {
  cwd?: string;
  env?: Record<string, string>;
  input?: string;
}

const pump = async (stream: ReadableStream<Uint8Array>, log: Log) => {
  const decoder = new TextDecoder();
  let rest = "";
  for await (const chunk of stream) {
    const lines = (rest + decoder.decode(chunk, { stream: true })).split(
      /\r?\n|\r/u
    );
    rest = lines.pop() ?? "";
    for (const line of lines) {
      log(line);
    }
  }
  if (rest) {
    log(rest);
  }
};

/** Runs a command, logging its output. Throws when it fails. */
export const run = async (
  command: string[],
  log: Log,
  { cwd, env, input }: RunOptions = {}
) => {
  const child = Bun.spawn(command, {
    cwd,
    env: { ...process.env, ...env },
    stderr: "pipe",
    stdin: input === undefined ? "ignore" : new TextEncoder().encode(input),
    stdout: "pipe",
  });
  const [code] = await Promise.all([
    child.exited,
    pump(child.stdout, log),
    pump(child.stderr, log),
  ]);
  if (code !== 0) {
    const shown = command
      .join(" ")
      .replace(" --progress plain", "")
      .slice(0, 80);
    throw new Error(`"${shown}" failed (exit ${code}). See the log for why.`);
  }
};

export type Run = typeof run;
