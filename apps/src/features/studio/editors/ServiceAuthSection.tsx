import { InfoTip } from "@/components/info-tip";
import { SearchableSelect } from "@/components/searchable-select";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { CredentialSlot, ExposedServiceElement, ExternalServiceElement, KeyPlace, ServiceAuthType } from "@/domain/model";
import type { Project } from "@/domain/project";
import { AUTH_SLOTS, SLOT_LABELS, authLabel, authTypesFor, changeAuthType, protocolOf, setSecret } from "@/domain/services";

type Service = ExposedServiceElement | ExternalServiceElement;
type Update = (change: (current: Service) => Service) => void;

/** What each way of signing in does, for a service we call and for one we offer. */
const HINTS: Record<"external" | "exposed", Record<ServiceAuthType, string>> = {
  external: {
    none: "The service needs no sign-in.",
    basic: "Sends the username and password with each call.",
    bearer: "Sends a token that you already have, such as a personal access token.",
    apiKey: "Sends a key in a header, in the query, or as metadata, whichever the service reads.",
    cookie: "Sends a session or token in a cookie, with its value read from an Environment variable.",
    oauth2: "Gets a token from the service's token URL with a client ID and secret, and refreshes it when it runs out.",
    jwt: "",
    action: "",
  },
  exposed: {
    none: "Anyone who can reach the service can call it.",
    basic: "A caller must send this username and password. Any other is refused.",
    bearer: "A caller must send this token. Any other is refused.",
    apiKey: "A caller must send this key, where it is set below. Any other is refused.",
    cookie: "A caller must send this cookie, such as a session. Any other value is refused. Issue it from an HTTP Response node, where HttpOnly, Secure, SameSite and its lifetime are set.",
    oauth2: "",
    jwt: "A caller must send a valid JWT in the Authorization Bearer header, verified against the Signing secret Environment variable.",
    action: "Runs a Server Action middleware before protected operations to verify the caller's session cookie, bearer token, or headers.",
  },
};

/**
 * How a call proves who it is: what we send to a service we call, or what a caller must send to one we offer. Each
 * protocol offers the ways that exist for it. A secret is never typed here: every credential is an Environment
 * variable, so the value lives with the environment and not in the project.
 */
export function ServiceAuthSection({ project, service, update }: { project: Project; service: Service; update: Update }) {
  const def = protocolOf(service.protocol);
  const side = service.kind === "exposedService" ? "exposed" : "external";
  const auth = service.auth;
  const environments = project.elements.filter((element) => element.kind === "siteProperty").map(({ id, name }) => ({ value: id, label: name }));
  const serverActions = project.elements.filter((element) => element.kind === "serverAction").map(({ id, name }) => ({ value: id, label: name }));
  const patch = (change: Partial<typeof auth>) => update((current) => ({ ...current, auth: { ...current.auth, ...change } }));

  return (
    <section aria-label="Authentication" className="mb-6 grid gap-3">
      <div className="flex items-center gap-1.5">
        <h3 className="text-sm font-semibold">Authentication</h3>
        <InfoTip label="About authentication">{side === "exposed" ? "What a caller must send is read from Environment variables, so no secret is saved in the project." : "Credentials are read from Environment variables, so no secret is saved in the project."}</InfoTip>
      </div>
      <div className="flex items-center gap-1.5">
        <Select value={auth.type} onValueChange={(value) => update((current) => ({ ...current, auth: changeAuthType(current.auth, value as ServiceAuthType, current.protocol) }))}>
          <SelectTrigger size="sm" className="w-64" aria-label="Authentication type">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {authTypesFor(service.protocol, side === "exposed").map((type) => (
              <SelectItem key={type} value={type}>
                {authLabel(type, service.protocol)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <InfoTip label="About this sign-in">{HINTS[side][auth.type]}</InfoTip>
      </div>

      {auth.type === "apiKey" && (
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="grid gap-1.5">
            <Label htmlFor="key-name">Key name</Label>
            <Input id="key-name" value={auth.keyName} placeholder="X-API-Key" onChange={(event) => patch({ keyName: event.target.value })} />
          </div>
          <div className="grid gap-1.5">
            <Label>Sent in</Label>
            {def.keyPlaces.length > 1 ? (
              <Select value={auth.keyIn} onValueChange={(value) => patch({ keyIn: value as KeyPlace })}>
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
            ) : (
              // The protocol has one place for it, so there is nothing to choose.
              <p className="flex h-8 items-center text-sm text-muted-foreground">{def.keyPlaces[0]?.label}</p>
            )}
          </div>
        </div>
      )}

      {auth.type === "cookie" && (
        <div className="grid gap-1.5 sm:max-w-80">
          <Label htmlFor="cookie-name">Cookie name</Label>
          <Input id="cookie-name" value={auth.keyName} placeholder="session" onChange={(event) => patch({ keyName: event.target.value })} />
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

      {side === "exposed" && auth.type === "action" && (
        <div className="grid gap-1.5 sm:max-w-80">
          <Label>Auth Action</Label>
          <SearchableSelect
            label="Auth Action"
            value={auth.authActionId || undefined}
            placeholder={serverActions.length === 0 ? "No Server Actions yet" : "Select Server Action"}
            className="w-full"
            options={serverActions}
            onChange={(id) => patch({ authActionId: id })}
          />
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

      {side === "exposed" && auth.type !== "none" && (
        <p className="text-xs text-muted-foreground">
          Applies to all operations by default. Mark individual routes Public below when anonymous access is required.
        </p>
      )}
    </section>
  );
}
