import type { LucideIcon } from "lucide-react";

import { ArrowUpRight } from "lucide-react";
import { Link } from "react-router";

import { cn } from "@/lib/utils";

export type OverviewMetricCardProps = {
  stat: {
    title: string;
    count: number;
    icon: LucideIcon;
    tone: string;
    path?: string;
  };
};
export function OverviewMetricCard({ stat }: OverviewMetricCardProps) {
  const content = (
    <div className="flex h-full min-w-0 flex-col gap-2 p-4 sm:px-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-2xl font-semibold tracking-tight tabular-nums wrap-anywhere sm:text-3xl">
          {stat.count}
        </span>
        <span
          className={cn(
            "flex size-8 shrink-0 items-center justify-center rounded-lg sm:size-9",
            stat.tone,
          )}
        >
          <stat.icon className="size-4 sm:size-[18px]" aria-hidden="true" />
        </span>
      </div>
      <div className="flex items-center gap-1 text-xs font-medium text-muted-foreground group-hover:text-primary sm:text-[13px]">
        {stat.title}
        {stat.path && <ArrowUpRight className="size-3.5" aria-hidden="true" />}
      </div>
    </div>
  );
  if (!stat.path) return <div className="bg-card">{content}</div>;
  return (
    <Link
      to={stat.path}
      className="group min-w-0 bg-card transition-colors hover:bg-muted focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
    >
      {content}
    </Link>
  );
}
