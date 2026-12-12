import { Layers3, MoreHorizontal, Trash2 } from "lucide-react";
import { Link } from "react-router";

import type { Resource } from "@/lib/api/types";
import type { indexResources } from "@/lib/resource-index";

import { ResourceLogo } from "@/components/ResourceLogo";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { ago } from "@/lib/format";
import { useSortableResourceCard } from "@/lib/hooks/useSortableResourceCard";

export type ProjectCardProps = {
  project: Resource;
  index: number;
  resourceIndex: ReturnType<typeof indexResources>;
  disabled: boolean;
};
export function ProjectCard({
  project: p,
  index,
  resourceIndex,
  disabled,
}: ProjectCardProps) {
  const { ref, handle } = useSortableResourceCard(p, index, disabled);
  const environmentCount = (resourceIndex.byParent.get(p.id) || []).filter(
    (resource) => resource.kind === "environment",
  ).length;
  return (
    <Card
      ref={ref}
      data-card-id={p.id}
      className="group relative min-w-0 gap-0 py-0 transition-colors hover:border-primary/40 focus-within:border-primary/40"
    >
      <CardContent className="p-4 sm:p-5">
        <div className="flex items-center gap-3">
          <ResourceLogo resource={p} reorderHandle={handle} />
          <div className="min-w-0 flex-1">
            <Link
              className="block truncate text-sm font-semibold after:absolute after:inset-0 after:rounded-xl focus-visible:outline-none focus-visible:after:ring-2 focus-visible:after:ring-ring group-hover:text-primary"
              title={p.name}
              to={`/projects/${p.id}`}
            >
              {p.name}
            </Link>
            <p className="mt-0.5 truncate text-xs text-muted-foreground">
              {resourceIndex.byId.get(p.teamId || "")?.name}
            </p>
          </div>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                variant="ghost"
                size="icon"
                aria-label="Project actions"
                className="relative z-10"
              >
                <MoreHorizontal />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent>
              <DropdownMenuItem
                disabled={!p.canWrite || !!p.data.deleting}
                data-project-action="edit"
                data-project-id={p.id}
              >
                Edit project
              </DropdownMenuItem>
              <DropdownMenuItem
                variant="destructive"
                disabled={
                  !p.canWrite ||
                  (!!p.data.deleting && p.data.deletionRoot !== p.id)
                }
                data-project-action="delete"
                data-project-id={p.id}
              >
                <Trash2 />
                {p.data.deleting ? "Retry deletion" : "Delete project"}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
        {!!p.data.deleting && (
          <Badge variant="secondary" className="mt-2">
            {p.data.deletionError ? "Cleanup failed" : "Deleting…"}
          </Badge>
        )}
        <div className="mt-4 flex flex-wrap items-center gap-1.5 border-t pt-3 text-xs text-muted-foreground">
          <Layers3 aria-hidden="true" className="size-3.5" />
          {environmentCount}{" "}
          {environmentCount === 1 ? "environment" : "environments"}
          <span className="ml-auto">{ago(p.updatedAt)}</span>
        </div>
      </CardContent>
    </Card>
  );
}
