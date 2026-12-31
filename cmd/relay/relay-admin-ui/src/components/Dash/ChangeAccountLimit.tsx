import { Dialog } from "@headlessui/react";
import { FormEvent, useEffect, useRef, useState } from "react";
import { RELAY_HOST } from "../../constants";

const primaryButton = "rounded-md bg-indigo-600 px-3 py-2 text-sm font-medium text-white hover:bg-indigo-700 focus:ring-2 focus:ring-indigo-500 disabled:opacity-50";
const cancelButton = "rounded-md bg-white px-3 py-2 text-sm font-medium text-gray-700 ring-1 ring-inset ring-gray-300 hover:bg-gray-50 focus:ring-2 focus:ring-indigo-500 disabled:opacity-50";

export default function ChangeAccountLimit({ hostname, currentLimit, onChanged }: {
  hostname: string;
  currentLimit: number;
  onChanged: () => void;
}): JSX.Element {
  const [input, setInput] = useState<string | null>(null);
  const [proposed, setProposed] = useState<number | null>(null);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const inFlight = useRef(false);
  const inputRef = useRef<HTMLInputElement>(null);
  const cancelRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (proposed !== null) cancelRef.current?.focus();
  }, [proposed]);

  const close = () => {
    if (inFlight.current) return;
    setInput(null);
    setProposed(null);
    setError("");
  };

  const review = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const value = input?.trim() ?? "";
    const limit = Number(value);
    if (!/^\d+$/.test(value) || !Number.isSafeInteger(limit)) {
      setError("Enter a whole number from 0 to 9,007,199,254,740,991.");
      return;
    }
    if (limit === currentLimit) {
      setError("Enter a limit different from the current limit.");
      return;
    }
    setError("");
    setProposed(limit);
  };

  const confirm = async () => {
    if (proposed === null || inFlight.current) return;
    inFlight.current = true;
    setSaving(true);
    setError("");
    try {
      const token = localStorage.getItem("admin_route_token");
      if (!token) throw new Error("Sign in again before changing the limit.");
      const response = await fetch(`${RELAY_HOST}/admin/pds/changeLimits`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Authorization: `Basic ${btoa(`admin:${token}`)}`,
        },
        body: JSON.stringify({ host: hostname, repo_limit: proposed }),
      });
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
    } catch (failure) {
      setError(`Could not change account limit: ${failure instanceof Error ? failure.message : "Request failed."}`);
      setSaving(false);
      inFlight.current = false;
      return;
    }
    // Keep confirmation locked until the detail view reloads.
    onChanged();
  };

  return (
    <>
      <button type="button" className={primaryButton} onClick={() => setInput(String(currentLimit))}>
        Change account limit
      </button>
      <Dialog open={input !== null} onClose={close} initialFocus={inputRef} className="relative z-10">
        <div className="fixed inset-0 bg-gray-500/75" aria-hidden="true" />
        <div className="fixed inset-0 overflow-y-auto">
          <div className="flex min-h-full items-center justify-center p-4">
            <Dialog.Panel className="w-full max-w-sm space-y-4 rounded-lg bg-white p-6 text-left shadow-xl">
              <Dialog.Title className="text-lg font-medium text-gray-900">Change account limit</Dialog.Title>
              <Dialog.Description className="break-all text-sm text-gray-700">{hostname}</Dialog.Description>
              <p className="text-sm">Current limit: <strong>{currentLimit.toLocaleString()}</strong></p>
              {proposed === null ? (
                <form id="review-account-limit" onSubmit={review}>
                  <label htmlFor="proposed-account-limit" className="block text-sm font-medium">Proposed limit</label>
                  <input
                    ref={inputRef}
                    id="proposed-account-limit"
                    type="text"
                    inputMode="numeric"
                    value={input ?? ""}
                    onChange={(event) => { setInput(event.target.value); setError(""); }}
                    aria-invalid={Boolean(error)}
                    aria-describedby={error ? "account-limit-error" : undefined}
                    className="mt-1 block w-full rounded-md border-gray-300 text-sm focus:border-indigo-500 focus:ring-indigo-500"
                  />
                </form>
              ) : (
                <p className="text-sm">Proposed limit: <strong>{proposed.toLocaleString()}</strong></p>
              )}
              {error && <p id="account-limit-error" role="alert" className="text-sm text-red-700">{error}</p>}
              <div className="flex flex-wrap justify-end gap-3">
                <button ref={cancelRef} type="button" className={cancelButton} onClick={close} disabled={saving}>Cancel</button>
                {proposed === null ? (
                  <button type="submit" form="review-account-limit" className={primaryButton}>Review change</button>
                ) : (
                  <button type="button" className={primaryButton} onClick={confirm} disabled={saving}>
                    {saving ? "Saving…" : "Confirm change"}
                  </button>
                )}
              </div>
            </Dialog.Panel>
          </div>
        </div>
      </Dialog>
    </>
  );
}
