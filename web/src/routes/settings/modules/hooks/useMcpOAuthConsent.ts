import type { FormEvent } from "react";

import { toastValidationError } from "@/lib/api/toaster";
import { useApiMutation } from "@/lib/api/use-api-mutation";

import type { McpTokenAccess } from "../generics";

import {
  mcpOAuthConsentResponseSchema,
  mcpTokenAccessSchema,
} from "../generics";
import { readMcpProjectForm } from "../utils";
import { useMcpTokens } from "./useMcpTokens";

type Consent = { request: string; approve: boolean } & Partial<McpTokenAccess>;

export function useMcpOAuthConsent(request: string) {
  const projects = useMcpTokens();
  const consent = useApiMutation({
    method: "POST",
    path: "/settings/mcp-oauth/authorize",
    body: (input: Consent) => input,
    schema: mcpOAuthConsentResponseSchema,
    onSuccess: ({ redirectUrl }) => window.location.assign(redirectUrl),
  });

  function authorize(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (consent.isPending) return;
    const parsed = mcpTokenAccessSchema.safeParse(
      readMcpProjectForm(new FormData(event.currentTarget)),
    );
    if (parsed.success)
      consent.mutate({ request, approve: true, ...parsed.data });
    else toastValidationError(parsed.error);
  }

  function cancel() {
    if (!consent.isPending) consent.mutate({ request, approve: false });
  }

  return { projects, pending: consent.isPending, authorize, cancel };
}
