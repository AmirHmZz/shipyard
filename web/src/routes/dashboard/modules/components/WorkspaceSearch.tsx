import { Search } from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";

import { useWorkspaceSearch } from "../hooks";
export type WorkspaceSearchProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
};
export function WorkspaceSearch({ open, onOpenChange }: WorkspaceSearchProps) {
  const { state, derived, handlers } = useWorkspaceSearch(onOpenChange);
  const { query } = state;
  const { matches } = derived;
  const { changeQuery, selectResource } = handlers;
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[85dvh] grid-cols-1 grid-rows-[auto_auto_minmax(0,1fr)] gap-4">
        <DialogHeader>
          <DialogTitle>Search workspace</DialogTitle>
          <DialogDescription>
            Find projects, applications, and infrastructure.
          </DialogDescription>
        </DialogHeader>
        <div className="relative">
          <Search
            className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
            aria-hidden="true"
          />
          <Input
            autoFocus
            aria-label="Search by name"
            placeholder="Search by name…"
            value={query}
            onChange={changeQuery}
            className="h-10 pl-9"
          />
        </div>
        <div
          className="flex max-h-80 min-h-0 flex-col gap-1 overflow-auto"
          onClick={selectResource}
        >
          {!matches.length && query && (
            <p
              role="status"
              className="py-6 text-center text-sm text-muted-foreground"
            >
              No matching resources
            </p>
          )}
          {matches.map((r) => (
            <Button
              key={r.id}
              variant="ghost"
              className="h-10 w-full justify-between focus-visible:ring-inset"
              data-resource-id={r.id}
            >
              <span className="truncate">{r.name}</span>
              <span className="shrink-0 rounded-md bg-muted px-2 py-0.5 text-xs font-normal text-muted-foreground">
                {r.kind}
              </span>
            </Button>
          ))}
        </div>
      </DialogContent>
    </Dialog>
  );
}
