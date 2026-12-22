export const DIALOG_EVENT = "ma-dialog-toggle";
export const dialogListeners = new Set<(dialogId: string, open: boolean) => void>();

export function dispatchDialogToggle(doc: Document, dialogId: string, open: boolean): void {
  const id = dialogId.trim();
  if (!id) return;
  for (const listener of dialogListeners) {
    listener(id, open);
  }
  doc.dispatchEvent(new CustomEvent(DIALOG_EVENT, { detail: { dialogId: id, open } }));
}
