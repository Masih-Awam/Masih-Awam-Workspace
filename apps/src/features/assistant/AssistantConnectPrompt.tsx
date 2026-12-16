import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { useLocation } from "react-router-dom";
import { Check, Copy, ExternalLink, Loader2, Settings2 } from "lucide-react";
import {
  configureNexus,
  pollDeviceConnect,
  startDeviceConnect,
  type DeviceConnectStart,
} from "@/adapters/assistant-api";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { connectUrl, validateNexusUrl } from "@/domain/assistant";
import { useAssistantStore } from "@/store/assistant-store";

export function ConnectPrompt() {
  const location = useLocation();
  const status = useAssistantStore((s) => s.status);
  const loadStatus = useAssistantStore((s) => s.loadStatus);

  const [device, setDevice] = useState<DeviceConnectStart | null>(null);
  const [pollState, setPollState] = useState<{ tick: number; interval: number } | null>(null);
  const [starting, setStarting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const [editingConfig, setEditingConfig] = useState(false);
  const [nexusUrl, setNexusUrl] = useState(status?.nexusUrl ?? "");
  const [clientId, setClientId] = useState(status?.clientId ?? "workspace");
  const [savingConfig, setSavingConfig] = useState(false);
  const activeRef = useRef(false);

  const stopPolling = useCallback(() => {
    activeRef.current = false;
    setPollState(null);
  }, []);

  useEffect(() => () => stopPolling(), [stopPolling]);

  useEffect(() => {
    if (!device || !pollState) return;
    let cancelled = false;
    const delayMs = Math.max(2, pollState.interval) * 1000;
    const id = window.setTimeout(async () => {
      if (cancelled || !activeRef.current) return;
      try {
        const res = await pollDeviceConnect();
        if (cancelled || !activeRef.current) return;
        if (res.status === "connected") {
          stopPolling();
          setDevice(null);
          await loadStatus();
          return;
        }
        if (res.status === "denied") {
          stopPolling();
          setDevice(null);
          setError("Sign-in was cancelled. Try connecting again.");
          return;
        }
        if (res.status === "expired") {
          stopPolling();
          setDevice(null);
          setError("The verification code expired. Start again.");
          return;
        }
        setPollState((prev) =>
          prev ? { tick: prev.tick + 1, interval: res.interval ?? prev.interval } : null,
        );
      } catch (err) {
        if (cancelled) return;
        stopPolling();
        setDevice(null);
        setError(err instanceof Error ? err.message : "Could not complete sign-in.");
      }
    }, delayMs);
    return () => {
      cancelled = true;
      window.clearTimeout(id);
    };
  }, [device, pollState, loadStatus, stopPolling]);

  const handleSaveConfig = async (event: FormEvent) => {
    event.preventDefault();
    const validation = validateNexusUrl(nexusUrl);
    if (validation) {
      setError(validation);
      return;
    }
    setError(null);
    setSavingConfig(true);
    try {
      await configureNexus(nexusUrl.trim(), clientId.trim());
      setEditingConfig(false);
      await loadStatus();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not save Nexus configuration.");
    } finally {
      setSavingConfig(false);
    }
  };

  const handleStartDevice = async () => {
    stopPolling();
    setError(null);
    setStarting(true);
    try {
      const started = await startDeviceConnect();
      activeRef.current = true;
      setDevice(started);
      setPollState({ tick: 0, interval: started.interval });
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not start sign-in.");
    } finally {
      setStarting(false);
    }
  };

  const handleCopy = async () => {
    if (!device) return;
    try {
      await navigator.clipboard.writeText(device.user_code);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    } catch {
      // Ignore clipboard failures in restricted contexts.
    }
  };

  if (!status?.configured || editingConfig) {
    return (
      <div className="flex flex-1 flex-col justify-center p-6">
        <div className="mx-auto w-full max-w-xs space-y-4">
          <div className="space-y-1 text-center">
            <p className="text-sm font-medium">Configure Masih Awam Nexus SSO</p>
            <p className="text-xs text-muted-foreground">
              Enter your running Masih Awam Nexus server URL to link your account via OIDC SSO.
            </p>
          </div>
          <form onSubmit={(e) => void handleSaveConfig(e)} className="grid gap-3" noValidate>
            <div className="grid gap-1.5">
              <Label htmlFor="nexus-server-url" className="text-xs">
                Nexus server URL
              </Label>
              <Input
                id="nexus-server-url"
                type="url"
                placeholder="https://nexus.example.com"
                value={nexusUrl}
                onChange={(e) => setNexusUrl(e.target.value)}
                disabled={savingConfig}
              />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="nexus-client-id" className="text-xs">
                Client ID
              </Label>
              <Input
                id="nexus-client-id"
                type="text"
                placeholder="workspace"
                value={clientId}
                onChange={(e) => setClientId(e.target.value)}
                disabled={savingConfig}
              />
            </div>
            {error && (
              <p role="alert" className="text-xs text-destructive">
                {error}
              </p>
            )}
            <div className="flex items-center gap-2">
              <Button type="submit" size="sm" className="flex-1" disabled={savingConfig}>
                {savingConfig ? "Saving..." : "Save & Continue"}
              </Button>
              {editingConfig && status?.configured && (
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  disabled={savingConfig}
                  onClick={() => {
                    setError(null);
                    setEditingConfig(false);
                  }}
                >
                  Cancel
                </Button>
              )}
            </div>
          </form>
        </div>
      </div>
    );
  }

  if (status.connectMode !== "device") {
    return (
      <div className="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center">
        <p className="text-sm font-medium">Connect your Masih Awam account</p>
        <p className="text-xs text-muted-foreground">
          The assistant runs on Masih Awam Nexus. Sign in there once via SSO; your Workspace keeps the connection on its server.
        </p>
        {status.nexusUrl && (
          <p className="max-w-full truncate font-mono text-[11px] text-muted-foreground" title={status.nexusUrl}>
            {status.nexusUrl}
          </p>
        )}
        <Button asChild size="sm">
          <a href={connectUrl(location.pathname + location.search)}>Connect with Masih Awam Nexus</a>
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="h-7 text-xs text-muted-foreground"
          onClick={() => {
            setError(null);
            setNexusUrl(status.nexusUrl ?? "");
            setClientId(status.clientId ?? "workspace");
            setEditingConfig(true);
          }}
        >
          <Settings2 className="mr-1.5 size-3.5" aria-hidden="true" />
          Change Nexus server
        </Button>
      </div>
    );
  }

  if (device) {
    const verifyHref = device.verification_uri_complete || device.verification_uri;
    return (
      <div className="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center">
        <p className="text-sm font-medium">Approve this Workspace on Masih Awam</p>
        <p className="text-xs text-muted-foreground">
          Open the sign-in page and confirm this verification code matches:
        </p>
        <div className="flex items-center gap-2 rounded-md border bg-muted/40 px-3 py-2">
          <code className="font-mono text-base font-semibold tracking-widest">{device.user_code}</code>
          <Button type="button" variant="ghost" size="icon-sm" aria-label="Copy verification code" onClick={handleCopy}>
            {copied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
          </Button>
        </div>
        <div className="flex items-center gap-2">
          <Button asChild size="sm">
            <a href={verifyHref} target="_blank" rel="noopener noreferrer">
              Open Masih Awam Sign-In
              <ExternalLink className="ml-1.5 size-3.5" />
            </a>
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => {
              stopPolling();
              setDevice(null);
            }}
          >
            Cancel
          </Button>
        </div>
        <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
          <Loader2 className="size-3 animate-spin" />
          Waiting for approval...
        </p>
      </div>
    );
  }

  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center">
      <p className="text-sm font-medium">Connect your Masih Awam account</p>
      <p className="text-xs text-muted-foreground">
        The assistant runs on Masih Awam Nexus. Approve a one-time code there via SSO; your Workspace keeps the connection on its server.
      </p>
      {status.nexusUrl && (
        <p className="max-w-full truncate font-mono text-[11px] text-muted-foreground" title={status.nexusUrl}>
          {status.nexusUrl}
        </p>
      )}
      {error && (
        <p role="alert" className="text-xs text-destructive">
          {error}
        </p>
      )}
      <Button type="button" size="sm" disabled={starting} onClick={handleStartDevice}>
        {starting ? "Starting..." : error ? "Try again" : "Connect with Masih Awam Nexus"}
      </Button>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        className="h-7 text-xs text-muted-foreground"
        onClick={() => {
          setError(null);
          setNexusUrl(status.nexusUrl ?? "");
          setClientId(status.clientId ?? "workspace");
          setEditingConfig(true);
        }}
      >
        <Settings2 className="mr-1.5 size-3.5" aria-hidden="true" />
        Change Nexus server
      </Button>
    </div>
  );
}
