import { InfoTip } from "@/components/info-tip";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { ExternalServiceElement, ServiceTlsMode } from "@/domain/model";
import { changeTlsMode, defaultTls, setTlsFile } from "@/domain/services";
import { CertInput } from "@/shared/components/database/CertInput";

type Update = (change: (current: ExternalServiceElement) => ExternalServiceElement) => void;

/**
 * How we reach a service we call: always over TLS, or mutual TLS when it asks us to prove who we are. A service we
 * offer has no such section, because the reverse proxy in front of the app ends its TLS.
 */
export function ServiceSecuritySection({ service, embedded, update }: { service: ExternalServiceElement; embedded: boolean; update: Update }) {
  // Services saved before TLS settings existed have none yet; they start as plain TLS.
  const tls = service.tls ?? defaultTls();
  const mutual = tls.mode === "mtls";
  const setFile = (slot: "ca" | "cert" | "key", file: Parameters<typeof setTlsFile>[2]) =>
    update((current) => ({ ...current, tls: setTlsFile(current.tls ?? defaultTls(), slot, file) }));
  const hint = mutual
    ? "Also proves who we are to the server. Provide the client certificate and key, and the CA certificate if the server uses a private CA."
    : "Checks the server certificate against the platform's trusted authorities, so nothing needs to be embedded. Add a CA certificate only if the server uses a private CA.";

  return (
    <section aria-label="Security" className={embedded ? "mb-6 grid gap-3" : "mb-6 grid max-w-xl gap-3"}>
      <div className="flex items-center gap-1.5">
        <h3 className="text-sm font-semibold">Security</h3>
        <InfoTip label="About security">Connections are always encrypted. Plain, non-TLS connections are not supported.</InfoTip>
      </div>
      <div className="flex items-center gap-1.5">
        <Select value={tls.mode} onValueChange={(value) => update((current) => ({ ...current, tls: changeTlsMode(current.tls ?? defaultTls(), value as ServiceTlsMode) }))}>
          <SelectTrigger size="sm" className="w-48" aria-label="TLS mode">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="tls">TLS</SelectItem>
            <SelectItem value="mtls">Mutual TLS (mTLS)</SelectItem>
          </SelectContent>
        </Select>
        <InfoTip label="About this TLS mode">{hint}</InfoTip>
      </div>
      <CertInput slot="ca" required={false} file={tls.files.ca} error={undefined} onChange={(file) => setFile("ca", file)} />
      {mutual && (
        <>
          <CertInput slot="cert" required file={tls.files.cert} error={undefined} onChange={(file) => setFile("cert", file)} />
          <CertInput slot="key" required file={tls.files.key} error={undefined} onChange={(file) => setFile("key", file)} />
        </>
      )}
    </section>
  );
}
