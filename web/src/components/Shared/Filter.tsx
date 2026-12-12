import type * as React from "react";

import { Search } from "lucide-react";

import { Input } from "@/components/ui/input";

export type FilterProps = {
  value: string;
  onChange: (s: string) => void;
  placeholder?: string;
};

export function Filter({
  value,
  onChange,
  placeholder = "Filter by name…",
}: FilterProps) {
  function handleInputChange(e: React.ChangeEvent<HTMLInputElement>) {
    return onChange(e.target.value);
  }

  return (
    <div className="relative w-full max-w-xs">
      <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
      <Input
        aria-label={placeholder}
        className="pl-9"
        value={value}
        onChange={handleInputChange}
        placeholder={placeholder}
      />
    </div>
  );
}
