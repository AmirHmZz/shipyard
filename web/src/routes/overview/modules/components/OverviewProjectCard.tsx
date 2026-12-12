import { Box, ChevronRight, Layers3 } from "lucide-react";
import { Link } from "react-router";

import type { Resource } from "@/lib/api/types";
import type { indexResources } from "@/lib/resource-index";

import { ResourceLogo } from "@/components/ResourceLogo";
import { Card } from "@/components/ui/card";
import { ago } from "@/lib/format";
export type OverviewProjectCardProps = {
  project: Resource;
  index: ReturnType<typeof indexResources>;
};
export function OverviewProjectCard({
  project: p,
  index,
}: OverviewProjectCardProps) {
  const environmentCount = (index.byParent.get(p.id) || []).filter(
    (resource) => resource.kind === "environment",
  ).length;
  const applicationCount = (index.byKind.get("application") || []).filter(
    (resource) =>
      resource.teamId === p.teamId &&
      index.byId.get(resource.parentId || "")?.parentId === p.id,
  ).length;
  return (
    <Link
      to={`/projects/${p.id}`}
      className="group min-w-0 rounded-xl focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
    >
      <Card className="h-full justify-between gap-4 p-4 transition-colors group-hover:border-primary/50 sm:p-5">
        <div className="flex items-center gap-3">
          <ResourceLogo resource={p} />
          <div className="min-w-0">
            <h3
              className="truncate text-sm font-semibold group-hover:text-primary"
              title={p.name}
            >
              {p.name}
            </h3>
            <p className="mt-0.5 truncate text-xs text-muted-foreground">
              {index.byId.get(p.teamId || "")?.name || "Team workspace"}
            </p>
          </div>
          <ChevronRight
            className="ml-auto size-4 shrink-0 text-muted-foreground group-hover:text-primary"
            aria-hidden="true"
          />
        </div>
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2 border-t pt-3 text-xs text-muted-foreground">
          <span className="flex items-center gap-1.5">
            <Layers3 className="size-3.5" aria-hidden="true" />
            {environmentCount}{" "}
            {environmentCount === 1 ? "environment" : "environments"}
          </span>
          <span className="flex items-center gap-1.5">
            <Box className="size-3.5" aria-hidden="true" />
            {applicationCount} {applicationCount === 1 ? "app" : "apps"}
          </span>
          <span className="ml-auto">{ago(p.updatedAt)}</span>
        </div>
      </Card>
    </Link>
  );
}
