import { FileCode2, GitBranch } from "lucide-react";
import { Link } from "react-router";

import type { Resource } from "@/lib/api/types";
import type { indexResources } from "@/lib/resource-index";

import { RepositoryName } from "@/components/repository-name";
import { ResourceLogo } from "@/components/ResourceLogo";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent } from "@/components/ui/card";
import { useSortableResourceCard } from "@/lib/hooks/useSortableResourceCard";
import { text } from "@/lib/resource-fields";

export type ApplicationCardProps = {
  resource: Resource;
  index: number;
  resourceIndex: ReturnType<typeof indexResources>;
  disabled: boolean;
};
export function ApplicationCard({
  resource: r,
  index,
  resourceIndex,
  disabled,
}: ApplicationCardProps) {
  const { ref, handle } = useSortableResourceCard(r, index, disabled);
  return (
    <Card
      ref={ref}
      data-card-id={r.id}
      className="group relative min-w-0 py-0 transition-colors hover:border-primary/40 focus-within:border-primary/40"
    >
      <CardContent className="p-4 sm:p-5">
        <div className="flex items-center gap-3">
          <ResourceLogo resource={r} reorderHandle={handle} />
          <div className="min-w-0 flex-1">
            <h3 className="truncate text-sm font-semibold">
              <Link
                className="after:absolute after:inset-0 after:rounded-xl focus-visible:outline-none focus-visible:after:ring-2 focus-visible:after:ring-ring group-hover:text-primary"
                title={r.name}
                to={`/applications/${r.id}`}
              >
                {r.name}
              </Link>
            </h3>
            <p className="mt-0.5 truncate text-xs text-muted-foreground">
              {text(r.data, "source") === "compose" ? (
                "Direct Compose"
              ) : (
                <RepositoryName
                  repository={text(r.data, "repository")}
                  provider={text(
                    resourceIndex.byId.get(text(r.data, "gitId"))?.data || {},
                    "provider",
                  )}
                />
              )}
            </p>
          </div>
          <Badge variant="secondary" className="font-mono text-[10px]">
            {text(r.data, "engine").toUpperCase()}
          </Badge>
        </div>
        {r.data.workload === "job" && (
          <Badge variant="outline" className="mt-2">
            Job
          </Badge>
        )}
        {!!r.data.deleting && (
          <Badge variant="secondary" className="mt-2">
            {r.data.deletionError ? "Cleanup failed" : "Deleting…"}
          </Badge>
        )}
        <div className="mt-4 flex items-center justify-between gap-3 border-t pt-3 text-xs text-muted-foreground">
          <span className="flex min-w-0 items-center gap-1.5">
            {text(r.data, "source") === "compose" ? (
              <FileCode2 className="size-3.5 shrink-0" />
            ) : (
              <GitBranch className="size-3.5 shrink-0" />
            )}
            <span className="truncate">
              {text(r.data, "source") === "compose"
                ? "compose.yaml"
                : text(r.data, "branch")}
            </span>
          </span>
          <span className="max-w-1/2 truncate">
            {resourceIndex.byId.get(text(r.data, "serverId"))?.name || "Server"}
          </span>
        </div>
      </CardContent>
    </Card>
  );
}
