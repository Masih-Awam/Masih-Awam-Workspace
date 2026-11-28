import { InfoTip } from "@/components/info-tip";
import { SearchableSelect } from "@/components/searchable-select";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { CredentialSlot, ExternalServiceElement, ServiceAuthType } from "@/domain/model";
import type { Project } from "@/domain/project";
import { AUTH_SLOTS, SLOT_LABELS, authLabel, changeAuthType, protocolOf, setSecret } from "@/domain/services";

type Update = (change: (current: ExternalServiceElement) => ExternalServiceElement) => void;

const HINTS: Record<ServiceAuthType, string> = {
  none: "The service needs no sign-in.",
  basic: "Sends the username and password with each call.",
  bearer: "Sends a token that you already have, such as a personal access token.",
  apiKey: "Sends a key in a header, in the query, or as metadata, whichever the service reads.",
  oauth2: "Gets a token from the service's token URL with a client ID and secret, and refreshes it when it runs out.",
};

/**
 * How a call proves who we are. Each protocol offers the ways that exist for it. A secret is never typed here:
 * every credential is an Environment variable, so the value lives with the environment and not in the project.
 */
export function ServiceAuthSection({ project, service, update }: { project: Project; service: ExternalServiceElement; update: Update }) {
  const def = protocolOf(service.protocol);
  const auth = service.auth;
  const environments = project.elements.filter((element) => element.kind === "siteProperty").map(({ id, name }) => ({ value: id, label: name }));
  const patch = (change: Partial<typeof auth>) => update((current) => ({ ...current, auth: { ...current.auth, ...change } }));

  return (
    <section aria-label="Authentication" className="mb-6 grid gap-3">
      <div className="flex items-center gap-1.5">
        <h3 className="text-sm font-semibold">Authentication</h3>
        <InfoTip label="About authentication">Credentials are read from Environment variables, so no secret is saved in the project.</InfoTip>
      </div>
      <div className="flex items-center gap-1.5">
        <Select value={auth.type} onValueChange={(value) => update((current) => ({ ...current, auth: changeAuthType(current.auth, value as ServiceAuthType, current.protocol) }))}>
          <SelectTrigger size="sm" className="w-64" aria-label="Authentication type">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {def.auth.map((type) => (
              <SelectItem key={type} value={type}>
                {authLabel(type, service.protocol)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <InfoTip label="About this sign-in">{HINTS[auth.type]}</InfoTip>
      </div>

      {auth.type === "apiKey" && (
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="grid gap-1.5">
            <Label htmlFor="key-name">Key name</Label>
            <Input id="key-name" value={auth.keyName} placeholder="X-API-Key" onChange={(event) => patch({ keyName: event.target.value })} />
          </div>
          <div className="grid gap-1.5">
            <Label>Sent in</Label>
            <Select value={auth.keyIn} onValueChange={(value) => patch({ keyIn: value as "header" | "query" })}>
              <SelectTrigger size="sm" className="w-full" aria-label="Where the key is sent">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {def.keyPlaces.map((place) => (
                  <SelectItem key={place.id} value={place.id}>
                    {place.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        </div>
      )}

      {auth.type === "oauth2" && (
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="grid gap-1.5">
            <Label htmlFor="token-url">Token URL</Label>
            <Input id="token-url" value={auth.tokenUrl} placeholder="https://auth.example.com/oauth/token" onChange={(event) => patch({ tokenUrl: event.target.value })} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="token-scope">
              Scope <span className="font-normal text-muted-foreground">(optional)</span>
            </Label>
            <Input id="token-scope" value={auth.scope} placeholder="mail.send" onChange={(event) => patch({ scope: event.target.value })} />
          </div>
        </div>
      )}

      {AUTH_SLOTS[auth.type].length > 0 && (
        <div className="grid gap-3 sm:grid-cols-2">
          {AUTH_SLOTS[auth.type].map((slot: CredentialSlot) => (
            <div key={slot} className="grid gap-1.5">
              <Label>{SLOT_LABELS[slot]}</Label>
              <SearchableSelect
                label={`${SLOT_LABELS[slot]} Environment variable`}
                value={auth.secrets[slot]}
                placeholder={environments.length === 0 ? "No Environment variables yet" : "Select Environment variable"}
                className="w-full"
                options={environments}
                onChange={(id) => update((current) => ({ ...current, auth: setSecret(current.auth, slot, id) }))}
              />
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
