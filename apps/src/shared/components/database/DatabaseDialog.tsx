import { useState } from "react";
import { saveConnection } from "@/adapters/data-api";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { DialogBody, ScrollableDialogContent } from "@/components/scrollable-dialog";
import { defaultConnection, validateConnection, type DbConnection } from "@/domain/database";
import { DatabaseForm } from "./DatabaseForm";

interface Props {
  /** The project whose connection this is: Save keeps it, with the password, in the sandbox. */
  projectId: string;
  initial?: DbConnection;
  onSave: (value: DbConnection) => void;
  onClose: () => void;
}

export function DatabaseDialog({ projectId, initial, onSave, onClose }: Props) {
  const [value, setValue] = useState<DbConnection>(initial ?? defaultConnection());
  const [password, setPassword] = useState("");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const valid = Object.keys(validateConnection(value)).length === 0;

  const save = async () => {
    setSaving(true);
    setError(null);
    const result = await saveConnection(projectId, value, password);
    setSaving(false);
    if (result.ok) onSave(value);
    else setError(result.message);
  };

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <ScrollableDialogContent className="sm:max-w-lg">
        <DialogHeader className="px-6 pt-6">
          <DialogTitle>Database connection</DialogTitle>
          <DialogDescription>Where this project stores its data.</DialogDescription>
        </DialogHeader>
        <DialogBody>
        <DatabaseForm
          value={value}
          password={password}
          onChange={setValue}
          onPasswordChange={setPassword}
          projectId={projectId}
        />
        </DialogBody>
        <DialogFooter className="items-center border-t px-6 py-4">
          {error && (
            <p role="alert" className="mr-auto text-sm text-destructive">
              {error}
            </p>
          )}
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button disabled={!valid || saving} onClick={() => void save()}>
            Save
          </Button>
        </DialogFooter>
      </ScrollableDialogContent>
    </Dialog>
  );
}
