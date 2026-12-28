import * as z from "zod/mini";

export const authProfileSchema = z.object({
  id: z.uuid(),
  name: z.string(),
  usernames: z.array(z.string()),
  version: z.number(),
  appliedVersion: z.number(),
});

export const authProfileListSchema = z.array(authProfileSchema);
export type AuthProfile = z.output<typeof authProfileSchema>;

export const authProfileInputSchema = z.object({
  name: z.string().check(z.trim(), z.minLength(1), z.maxLength(120)),
  version: z.number(),
  users: z
    .array(
      z.object({
        username: z
          .string()
          .check(z.regex(/^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$/)),
        password: z
          .string()
          .check(
            z.refine(
              (password) => new TextEncoder().encode(password).length <= 72,
              "Passwords must be at most 72 bytes.",
            ),
          ),
      }),
    )
    .check(z.minLength(1), z.maxLength(16)),
});
export type AuthProfileInput = z.output<typeof authProfileInputSchema>;

export const authMatchSchema = z.enum(["exact", "subtree", "regex"]);
const authRuleSchema = z.object({
  match: authMatchSchema,
  path: z.string(),
  profileId: z.string(),
});
export const authRuleDraftsSchema = z.array(
  z.extend(authRuleSchema, { id: z.number() }),
);
export const routeAuthRulesSchema = z
  .array(
    z.extend(authRuleSchema, {
      path: z.string().check(z.minLength(1), z.maxLength(256)),
      profileId: z.uuid(),
    }),
  )
  .check(z.maxLength(16));

export function authRuleDrafts(value: unknown) {
  const parsed = z.array(authRuleSchema).safeParse(value);
  return parsed.data?.map((rule, id) => ({ ...rule, id })) ?? [];
}
