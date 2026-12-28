import { ErrorState, Loading } from "@/components/Shared";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Spinner } from "@/components/ui/spinner";

import { useMcpOAuthConsent } from "../hooks";
import { McpProjectPicker } from "./McpProjectPicker";

export type McpOAuthConsentProps = { request: string };
export function McpOAuthConsent({ request }: McpOAuthConsentProps) {
  const { projects, pending, authorize, cancel } = useMcpOAuthConsent(request);

  return (
    <Card className="w-full max-w-xl gap-4 p-5 sm:p-6">
      <header className="space-y-1">
        <h1 className="text-xl font-semibold">Connect ChatGPT to Shipyard</h1>
        <p className="text-sm text-muted-foreground">
          Select the projects ChatGPT can read and any application permissions
          it can use. Manage this connection under Settings → MCP access.
        </p>
      </header>
      <form className="flex flex-col gap-4" onSubmit={authorize}>
        {projects.isPending && <Loading />}
        {projects.isError && <ErrorState error={projects.error} />}
        {projects.data && (
          <McpProjectPicker
            projects={projects.data.projects}
            projectIds={[]}
            projectPermissions={{}}
            pending={pending}
          />
        )}
        <div className="flex justify-end gap-2">
          <Button
            type="button"
            variant="outline"
            disabled={pending}
            onClick={cancel}
          >
            Cancel
          </Button>
          <Button
            type="submit"
            disabled={pending || !projects.data?.projects.length}
          >
            {pending && <Spinner />}
            Connect ChatGPT
          </Button>
        </div>
      </form>
    </Card>
  );
}
