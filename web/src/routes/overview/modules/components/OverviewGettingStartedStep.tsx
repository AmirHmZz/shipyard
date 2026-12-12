import { CheckCircle2 } from "lucide-react";

import { Button } from "@/components/ui/button";
export type OverviewGettingStartedStepProps = {
  step: {
    kind: string;
    label: string;
    detail: string;
    done: boolean;
    number: number;
  };
};
export function OverviewGettingStartedStep({
  step: s,
}: OverviewGettingStartedStepProps) {
  const { done, number } = s;
  return (
    <Button
      variant="outline"
      className="h-auto justify-start gap-3 border-border bg-background/50 p-3 text-left whitespace-normal shadow-none"
      data-overview-kind={s.kind}
    >
      {done ? (
        <>
          <CheckCircle2 aria-hidden="true" className="size-6 text-success" />
          <span className="sr-only">Completed</span>
        </>
      ) : (
        <span className="flex size-6 shrink-0 items-center justify-center rounded-full border bg-card font-mono text-xs text-muted-foreground">
          {number}
        </span>
      )}
      <span>
        <span className="block text-sm font-medium">{s.label}</span>
        <span className="mt-0.5 block text-xs leading-5 font-normal text-muted-foreground">
          {s.detail}
        </span>
      </span>
    </Button>
  );
}
