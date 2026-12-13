import type { FormEvent } from "react";

import { Save } from "lucide-react";
import { useId } from "react";

import { InputField } from "@/components/InputField";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { toastValidationError } from "@/lib/api/toaster";

import type { ServiceJob } from "../generics/jobs";

import { serviceJobSchema } from "../generics/jobs";
import { useSaveServiceJob } from "../hooks/useSaveServiceJob";

export type ServiceJobFormProps = {
  appId: string;
  job?: ServiceJob;
  services: string[];
  onSaved: (job: ServiceJob) => void;
  onCancel: () => void;
};
export function ServiceJobForm({
  appId,
  job,
  services,
  onSaved,
  onCancel,
}: ServiceJobFormProps) {
  const save = useSaveServiceJob(appId);
  const fieldId = useId();
  const nameId = fieldId + "-name";
  const executableId = fieldId + "-executable";
  const currentService = job?.service || "";
  const missingService = currentService && !services.includes(currentService);

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const args = String(data.get("arguments") ?? "");
    const command = [String(data.get("executable") ?? "").trim()];
    if (args) command.push(...args.split(/\r?\n/));
    const parsed = serviceJobSchema.safeParse({
      id: job?.id || "",
      version: job?.version || 0,
      name: String(data.get("name") ?? "").trim(),
      service: String(data.get("service") ?? services[0] ?? currentService),
      command,
    });
    if (!parsed.success) {
      toastValidationError(parsed.error);
      return;
    }
    save.mutate(parsed.data, { onSuccess: onSaved });
  }

  return (
    <form onSubmit={submit} className="rounded-xl border bg-card p-5">
      <fieldset disabled={save.isPending} className="flex flex-col gap-4">
        <InputField
          label="Name"
          labelProps={{ htmlFor: nameId }}
          inputProps={{
            id: nameId,
            name: "name",
            required: true,
            defaultValue: job?.name,
          }}
        />
        {services.length > 1 && (
          <label className="flex flex-col gap-2 text-sm font-medium">
            Source service
            <select
              name="service"
              defaultValue={currentService}
              required
              className="h-9 rounded-md border bg-background px-3"
            >
              <option value="">Select a deployed service</option>
              {missingService && (
                <option value={currentService} disabled>
                  {currentService} (unavailable)
                </option>
              )}
              {services.map((service) => (
                <option key={service} value={service}>
                  {service}
                </option>
              ))}
            </select>
          </label>
        )}
        {services.length === 1 && (
          <p className="text-sm text-muted-foreground">
            Source service {services[0]}
          </p>
        )}
        <InputField
          label="Executable"
          labelProps={{ htmlFor: executableId }}
          inputProps={{
            id: executableId,
            name: "executable",
            required: true,
            defaultValue: job?.command[0],
            placeholder: "python",
          }}
        />
        <label className="flex flex-col gap-2 text-sm font-medium">
          Arguments, one per line
          <Textarea
            name="arguments"
            defaultValue={job?.command.slice(1).join("\n")}
          />
        </label>
        <div className="flex items-center gap-2">
          <Button type="submit">
            <Save /> Save job
          </Button>
          <Button type="button" variant="outline" onClick={onCancel}>
            Cancel
          </Button>
        </div>
      </fieldset>
    </form>
  );
}
