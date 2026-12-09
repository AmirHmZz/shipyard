import { FormField } from "@/components/FormField";
import { SelectControl } from "@/components/SelectControl";
import { describeError } from "@/lib/api/translate-error";
import { useTeamIngress } from "@/lib/hooks/useTeamIngress";

export type IngressAddressFieldProps = {
  teamId: string;
  serverId: string;
  value: string;
  onValueChange: (value: string) => void;
  label?: string;
  disabled?: boolean;
};

export function IngressAddressField({
  teamId,
  serverId,
  value,
  onValueChange,
  label = "Ingress IP",
  disabled = false,
}: IngressAddressFieldProps) {
  const query = useTeamIngress(teamId, !!serverId);
  const options = (query.data ?? [])
    .filter((address) => address.serverId === serverId)
    .map((address) => ({ value: address.id, label: address.address }));
  return (
    <FormField label={label} labelProps={{}}>
      <SelectControl
        value={
          options.some((option) => option.value === value) ? value : undefined
        }
        onValueChange={onValueChange}
        options={options}
        disabled={disabled || options.length === 0}
        placeholder="Select a granted IP"
        triggerProps={{ className: "w-full", "aria-label": label }}
      />
      {query.error && (
        <p className="text-xs text-destructive">{describeError(query.error)}</p>
      )}
      {query.isSuccess && options.length === 0 && (
        <p className="text-xs text-muted-foreground">
          This team has no ingress IP grants on the selected server.
        </p>
      )}
    </FormField>
  );
}
