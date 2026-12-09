import * as z from "zod/mini";

import { resourceResponseSchema } from "./resources";

export const ingressOptionSchema = z.object({
  id: z.string(),
  address: z.string(),
  serverId: z.string(),
});

export const teamIngressSchema = z.array(ingressOptionSchema);

export const serverIngressSchema = z.object({
  addresses: z.array(resourceResponseSchema),
  detected: z.array(z.object({ address: z.string(), interface: z.string() })),
  discoveryError: z.string(),
  migration: z.nullable(z.object({ state: z.string(), error: z.string() })),
});
