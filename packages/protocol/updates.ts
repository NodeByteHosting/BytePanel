import { z } from "zod";

export const UPDATES_URL =
  "https://nodebytehosting.github.io/BytePanel/updates/v1.json";

const releaseSchema = z.object({
  commit: z.object({
    date: z.string().nullable(),
    message: z.string(),
    sha: z.string(),
    url: z.string(),
  }),
  name: z.string(),
  prerelease: z.boolean(),
  publishedAt: z.string().nullable(),
  tag: z.string(),
  url: z.string(),
  version: z.string(),
});

const productSchema = z.object({
  beta: releaseSchema.nullable(),
  stable: releaseSchema.nullable(),
});

export const updatesSchema = z.object({
  generatedAt: z.string(),
  products: z.object({
    agent: productSchema,
    bytepay: productSchema,
    panel: productSchema,
  }),
});

export type ProductRelease = z.infer<typeof releaseSchema>;
export type Updates = z.infer<typeof updatesSchema>;
export type Product = keyof Updates["products"];
