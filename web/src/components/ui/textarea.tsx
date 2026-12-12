import * as React from "react";

import { useConfigurationChanges } from "@/lib/configuration-state";
import { cn } from "@/lib/utils";

export type TextareaProps = React.ComponentProps<"textarea">;
function Textarea({ className, ...props }: TextareaProps) {
  function handletextareaChange(event: React.ChangeEvent<HTMLTextAreaElement>) {
    changes.change();
    props.onChange?.(event);
  }

  const changes = useConfigurationChanges();
  return (
    <textarea
      data-slot="textarea"
      className={cn(
        "flex field-sizing-content min-h-16 w-full rounded-md border border-input bg-card px-3 py-2 text-base shadow-xs transition-[border-color,box-shadow] outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/25 disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive aria-invalid:ring-destructive/20 md:text-sm dark:aria-invalid:ring-destructive/40",
        className,
      )}
      {...props}
      onChange={handletextareaChange}
    />
  );
}

export { Textarea };
