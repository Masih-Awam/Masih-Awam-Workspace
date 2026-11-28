import { useState } from "react";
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
import { DatabaseForm } from "@/features/projects/DatabaseForm";

interface Props {
  initial?: DbConnection;
  onSave: (value: DbConnection) => void;
  onClose: () => void;
}

export function DatabaseDialog({ initial, onSave, onClose }: Props) {
  const [value, setValue] = useState<DbConnection>(initial ?? defaultConnection());
  const [password, setPassword] = useState("");
  const valid = Object.keys(validateConnection(value)).length === 0;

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
        />
        </DialogBody>
        <DialogFooter className="border-t px-6 py-4">
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button disabled={!valid} onClick={() => onSave(value)}>
            Save
          </Button>
        </DialogFooter>
      </ScrollableDialogContent>
    </Dialog>
  );
}
