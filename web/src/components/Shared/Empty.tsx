import type { ReactNode } from "react";

import { Box } from "lucide-react";

import { Card, CardContent } from "@/components/ui/card";

export type EmptyProps = {
  title: string;
  description: string;
  action?: ReactNode;
  icon?: ReactNode;
};

export function Empty({ title, description, action, icon }: EmptyProps) {
  return (
    <Card className="border-dashed border-input py-0 shadow-none">
      <CardContent className="flex min-h-52 flex-col items-center justify-center px-5 py-8 text-center">
        <div className="mb-4 flex size-12 items-center justify-center rounded-xl bg-accent text-accent-foreground">
          {icon || <Box className="size-5" />}
        </div>
        <h3 className="font-semibold tracking-tight">{title}</h3>
        <p className="mt-1.5 max-w-md text-sm leading-relaxed text-muted-foreground not-last:mb-5">
          {description}
        </p>
        {action}
      </CardContent>
    </Card>
  );
}
