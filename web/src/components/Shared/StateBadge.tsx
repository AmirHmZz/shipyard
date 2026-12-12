import { Circle } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Spinner } from "@/components/ui/spinner";
import { cn } from "@/lib/utils";

export type StateBadgeProps = { state?: string; className?: string };

export function StateBadge({ state, className }: StateBadgeProps) {
  const healthy = [
    "healthy",
    "ready",
    "running",
    "connected",
    "done",
    "online",
    "prepared",
    "succeeded",
  ].includes(state || "");
  const failed = [
    "failed",
    "recovery_failed",
    "stop_failed",
    "conflict",
    "offline",
    "renewal_failed",
    "timed_out",
  ].includes(state || "");
  const pending = [
    "queued",
    "building",
    "deploying",
    "issuing",
    "pending",
    "stopping",
    "retry_wait",
    "cancelling",
  ].includes(state || "");
  let appearance = "border-transparent bg-muted text-muted-foreground";
  if (pending) appearance = "border-warning/20 bg-warning/10 text-warning";
  if (failed)
    appearance = "border-destructive/20 bg-destructive/8 text-destructive";
  if (healthy) appearance = "border-success/20 bg-success/8 text-success";
  return (
    <Badge
      variant="outline"
      className={cn(
        "gap-1.5 rounded-full text-xs capitalize",
        appearance,
        className,
      )}
    >
      {pending ? (
        <Spinner className="size-3" />
      ) : (
        <Circle
          className={`size-1.5 ${healthy || failed ? "fill-current" : ""}`}
        />
      )}{" "}
      {(state || "not deployed").replaceAll("_", " ")}
    </Badge>
  );
}
