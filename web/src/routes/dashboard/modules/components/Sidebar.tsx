import { Anchor, Info } from "lucide-react";
import { Link, NavLink } from "react-router";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { useBuildInfo } from "@/lib/hooks/useBuildInfo";
import { useResources } from "@/lib/hooks/useResources";
import { formatBuildVersion } from "@/lib/sidebar";
import { cn } from "@/lib/utils";

import { navigation } from "../generics";

export type SidebarProps = {
  close?: () => void;
  collapsed?: boolean;
  admin: boolean;
};
export function Sidebar({ close, collapsed = false, admin }: SidebarProps) {
  const build = useBuildInfo();
  const version = formatBuildVersion(
    build.error ? undefined : build.data?.version,
  );
  const versionLabel = version ? `SHIPYARD ${version}` : "SHIPYARD";
  const projectCount = useResources((resources) =>
    resources.reduce(
      (count, resource) => count + Number(resource.kind === "project"),
      0,
    ),
  );
  const items = navigation.filter((item) => !item.adminOnly || admin);
  return (
    <div
      className="group/sidebar flex h-full min-h-0 flex-col bg-sidebar text-sidebar-foreground"
      data-collapsed={collapsed}
    >
      <Link
        to="/"
        onClick={close}
        aria-label="Shipyard overview"
        className={cn(
          "my-6 flex shrink-0 items-center gap-2.5 rounded-md focus-visible:outline-2 focus-visible:outline-sidebar-primary",
          collapsed ? "justify-center px-0" : "px-6",
        )}
      >
        <div className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-sidebar-primary text-sidebar">
          <Anchor className="size-5" />
        </div>
        <span
          className={cn(
            "text-xl font-semibold tracking-tight text-white",
            collapsed && "sr-only",
          )}
        >
          shipyard<span className="text-sidebar-primary">.</span>
        </span>
        <Badge
          variant="outline"
          className={cn(
            "rounded-md border-sidebar-border px-1.5 font-mono text-[10px] font-normal text-sidebar-foreground",
            collapsed && "hidden",
          )}
        >
          BETA
        </Badge>
      </Link>
      <nav
        aria-label="Main navigation"
        className={cn(
          "flex min-h-0 flex-col gap-1 overflow-y-auto py-1 [scrollbar-color:var(--sidebar-border)_transparent]",
          collapsed ? "px-2" : "px-3",
        )}
      >
        {items.map((item, i) => (
          <div key={item.path}>
            {item.group !== items[i - 1]?.group && !collapsed && (
              <div
                className={cn(
                  "mb-2 px-3 text-[11px] font-semibold tracking-widest text-sidebar-foreground/80 uppercase",
                  i > 0 && "mt-5",
                )}
              >
                {item.group}
              </div>
            )}
            {collapsed && i > 0 && item.group !== items[i - 1]?.group && (
              <Separator className="my-2 bg-sidebar-border" />
            )}
            <Tooltip>
              <TooltipTrigger asChild>
                <NavLink
                  to={item.path}
                  prefetch="intent"
                  end={item.path === "/"}
                  onClick={close}
                  className="flex min-h-10 items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors hover:bg-white/7 hover:text-white focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-sidebar-primary aria-[current=page]:bg-sidebar-accent aria-[current=page]:text-sidebar-primary aria-[current=page]:shadow-[inset_3px_0_currentColor] group-data-[collapsed=true]/sidebar:justify-center group-data-[collapsed=true]/sidebar:px-0"
                >
                  <item.icon className="size-[17px] shrink-0" />
                  <span className={collapsed ? "sr-only" : undefined}>
                    {item.label}
                  </span>
                  {item.label === "Projects" && !collapsed && (
                    <span className="ml-auto rounded-md bg-white/8 px-2 py-0.5 text-xs tabular-nums">
                      {projectCount.data || 0}
                    </span>
                  )}
                </NavLink>
              </TooltipTrigger>
              <TooltipContent
                side="right"
                className={collapsed ? undefined : "hidden"}
              >
                {item.label}
              </TooltipContent>
            </Tooltip>
          </div>
        ))}
      </nav>
      <div
        className={cn(
          "mt-auto shrink-0 border-t border-sidebar-border",
          collapsed ? "flex justify-center p-2" : "p-5",
        )}
      >
        {collapsed ? (
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="ghost"
                size="icon"
                className="hover:bg-white/10 hover:text-white"
                aria-label={versionLabel}
              >
                <Info className="size-4" />
              </Button>
            </TooltipTrigger>
            <TooltipContent side="right">{versionLabel}</TooltipContent>
          </Tooltip>
        ) : (
          <div className="flex items-center gap-2 font-mono text-xs text-sidebar-foreground/80">
            <Info className="size-3.5 shrink-0" aria-hidden="true" />
            <span className="truncate" title={versionLabel}>
              {versionLabel}
            </span>
          </div>
        )}
      </div>
    </div>
  );
}
