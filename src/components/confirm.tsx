"use client";

import { createContext, useCallback, useContext, useRef, useState } from "react";
import { TriangleAlert } from "lucide-react";
import { Button } from "./ui";

interface ConfirmOptions {
  title: string;
  description?: string;
  confirmLabel?: string;
}

type ConfirmFn = (options: ConfirmOptions) => Promise<boolean>;

const ConfirmContext = createContext<ConfirmFn>(async () => false);

/** `const confirm = useConfirm(); if (await confirm({...})) ...` */
export const useConfirm = () => useContext(ConfirmContext);

export function ConfirmProvider({ children }: { children: React.ReactNode }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const resolver = useRef<((ok: boolean) => void) | null>(null);
  const [options, setOptions] = useState<ConfirmOptions | null>(null);

  const confirm = useCallback<ConfirmFn>((opts) => {
    resolver.current?.(false);
    setOptions(opts);
    dialog.current?.showModal();
    return new Promise((resolve) => {
      resolver.current = resolve;
    });
  }, []);

  const close = (ok: boolean) => {
    resolver.current?.(ok);
    resolver.current = null;
    dialog.current?.close();
  };

  return (
    <ConfirmContext value={confirm}>
      {children}
      <dialog
        ref={dialog}
        onCancel={() => close(false)}
        onClick={(e) => e.target === dialog.current && close(false)}
        className="m-auto w-[min(28rem,calc(100vw-2rem))] rounded-xl border border-border bg-surface p-0 text-fg shadow-2xl"
      >
        <div className="flex gap-4 p-5">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-red-500/10 text-red-500">
            <TriangleAlert className="size-5" />
          </div>
          <div className="min-w-0">
            <h2 className="font-semibold">{options?.title}</h2>
            {options?.description && <p className="mt-1 text-sm text-muted">{options.description}</p>}
          </div>
        </div>
        <div className="flex justify-end gap-2 border-t border-border bg-surface-2/50 px-5 py-3">
          <Button variant="ghost" onClick={() => close(false)}>
            Cancel
          </Button>
          <Button variant="danger" autoFocus onClick={() => close(true)}>
            {options?.confirmLabel ?? "Delete"}
          </Button>
        </div>
      </dialog>
    </ConfirmContext>
  );
}
