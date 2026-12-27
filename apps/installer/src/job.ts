export type JobStatus = "done" | "failed" | "running";

export interface JobView {
  error?: string;
  /** Position to ask for next. */
  next: number;
  lines: string[];
  status: JobStatus;
  step: string;
}

const MAX_LINES = 20_000;

/** One change being applied, with the log the browser polls. */
export class Job {
  #dropped = 0;
  #error?: string;
  #lines: string[] = [];
  #status: JobStatus = "running";
  #step = "Starting";

  constructor(work: (job: Job) => Promise<void>) {
    void this.#run(work);
  }

  async #run(work: (job: Job) => Promise<void>) {
    try {
      await work(this);
      this.#status = "done";
      this.step("Finished");
    } catch (error) {
      this.#error = error instanceof Error ? error.message : String(error);
      this.log(`Error: ${this.#error}`);
      this.#status = "failed";
    }
  }

  get running() {
    return this.#status === "running";
  }

  log = (line: string) => {
    this.#lines.push(line);
    if (this.#lines.length > MAX_LINES) {
      this.#lines.shift();
      this.#dropped += 1;
    }
  };

  step = (text: string) => {
    this.#step = text;
    this.log(`== ${text}`);
  };

  view(from: number): JobView {
    return {
      error: this.#error,
      lines: this.#lines.slice(Math.max(0, from - this.#dropped)),
      next: this.#dropped + this.#lines.length,
      status: this.#status,
      step: this.#step,
    };
  }
}
