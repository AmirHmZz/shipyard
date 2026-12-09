import type { MouseEvent } from "react";

import { Link } from "react-router";

import type { Resource } from "@/lib/api/types";

import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ConfigurationSurface";
import { ErrorState, Loading } from "@/components/Shared";
import { Button } from "@/components/ui/button";
import { apiPath } from "@/lib/paths";

import { useRegisterIngress } from "../hooks/useRegisterIngress";
import { useRemoveIngress } from "../hooks/useRemoveIngress";
import { useRetryIngress } from "../hooks/useRetryIngress";
import { useServerIngress } from "../hooks/useServerIngress";

export type IngressSettingsProps = {
  server: Resource;
  onOpenChange: (open: boolean) => void;
};

export function IngressSettings({
  server,
  onOpenChange,
}: IngressSettingsProps) {
  const query = useServerIngress(server.id);
  const register = useRegisterIngress(server.id);
  const remove = useRemoveIngress(server.id);
  const retry = useRetryIngress(server.id);
  const back = apiPath`/configure/ingress/${server.id}`;
  const registered = new Set(
    query.data?.addresses.map((resource) => resource.name),
  );
  const detected = new Map(
    query.data?.detected.map((item) => [item.address, item.interface]),
  );
  const unregistered = [...detected].filter(
    ([address]) => !registered.has(address),
  );
  const migration = query.data?.migration;

  function refresh() {
    void query.refetch();
  }
  function close() {
    onOpenChange(false);
  }
  function registerAddress(event: MouseEvent<HTMLButtonElement>) {
    const address = event.currentTarget.dataset.address;
    if (address) register.mutate(address);
  }
  function removeAddress(event: MouseEvent<HTMLButtonElement>) {
    const id = event.currentTarget.dataset.id;
    if (id) remove.mutate(id);
  }
  function retryMigration() {
    retry.mutate();
  }

  return (
    <Dialog open onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>Ingress IPs · {server.name}</DialogTitle>
          <DialogDescription>
            Register public IPs on this host and grant them to teams for domain
            and TCP routes.
          </DialogDescription>
        </DialogHeader>
        {query.isPending && <Loading />}
        {query.error && <ErrorState error={query.error} />}
        {query.data?.discoveryError && (
          <p role="alert" className="text-sm text-destructive">
            {query.data.discoveryError}
          </p>
        )}
        {migration && (
          <div
            className="flex flex-wrap items-center gap-2 text-sm"
            role="status"
          >
            <p>
              Ingress migration {migration.state}. {migration.error}
            </p>
            {migration.state === "failed" && (
              <Button
                type="button"
                variant="outline"
                onClick={retryMigration}
                disabled={retry.isPending}
              >
                Retry migration
              </Button>
            )}
          </div>
        )}
        {query.data?.addresses.length ? (
          <ul
            aria-label="Registered ingress IPs"
            className="flex flex-col divide-y"
          >
            {query.data.addresses.map((resource) => (
              <li
                key={resource.id}
                className="flex flex-wrap items-center justify-between gap-2 py-2"
              >
                <div>
                  <p className="font-mono text-sm">{resource.name}</p>
                  <p className="text-xs text-muted-foreground">
                    {detected.get(resource.name) ||
                      (query.data.discoveryError
                        ? "Host status unavailable"
                        : "Missing from host")}
                  </p>
                </div>
                <div className="flex gap-2">
                  <Button variant="outline" size="sm" asChild>
                    <Link
                      to={
                        apiPath`/configure/access/${resource.id}` +
                        "?return=" +
                        encodeURIComponent(back)
                      }
                    >
                      Team access
                    </Link>
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    data-id={resource.id}
                    onClick={removeAddress}
                    disabled={remove.isPending}
                  >
                    Remove
                  </Button>
                </div>
              </li>
            ))}
          </ul>
        ) : null}
        {unregistered.length > 0 && (
          <ul
            aria-label="Detected ingress IPs"
            className="flex flex-col divide-y"
          >
            {unregistered.map(([address, name]) => (
              <li
                key={address}
                className="flex items-center justify-between gap-2 py-2"
              >
                <div>
                  <p className="font-mono text-sm">{address}</p>
                  <p className="text-xs text-muted-foreground">{name}</p>
                </div>
                <Button
                  type="button"
                  size="sm"
                  data-address={address}
                  onClick={registerAddress}
                  disabled={register.isPending}
                >
                  Register
                </Button>
              </li>
            ))}
          </ul>
        )}
        {query.isSuccess &&
          !registered.size &&
          !detected.size &&
          !query.data.discoveryError && (
            <p className="text-sm text-muted-foreground">
              No public IPs were detected.
            </p>
          )}
        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            onClick={refresh}
            disabled={query.isFetching}
          >
            Refresh addresses
          </Button>
          <Button type="button" variant="outline" onClick={close}>
            Close
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
