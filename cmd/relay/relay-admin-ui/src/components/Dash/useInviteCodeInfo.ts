import { useEffect, useRef, useState } from "react";
import { RELAY_HOST } from "../../constants";
import type { PDS } from "../../models/pds";

export interface InviteCodeInfo {
  inviteCodeRequired: boolean | null;
  inviteCodeCheckStatus: "reported" | "not_reported" | "unavailable";
  inviteCodeCheckedAt?: string;
}

const unavailable: InviteCodeInfo = {
  inviteCodeRequired: null,
  inviteCodeCheckStatus: "unavailable",
};

export function inviteCodeLabel(info: InviteCodeInfo | undefined): string {
  if (!info) return "Checking…";
  if (info.inviteCodeRequired === true) return "Required";
  if (info.inviteCodeRequired === false) return "Not required";
  return "Unknown";
}

export function useInviteCodeInfo(
  list: PDS[] | null,
  pageNum: number,
  pageSize: number,
  adminToken: string,
): ReadonlyMap<string, InviteCodeInfo> {
  const cache = useRef(new Map<string, { info: InviteCodeInfo; expiresAt: number }>());
  const [results, setResults] = useState<ReadonlyMap<string, InviteCodeInfo>>(new Map());

  useEffect(() => {
    if (!list || !adminToken) return;
    const controller = new AbortController();
    const hosts = list.slice((pageNum - 1) * pageSize, pageNum * pageSize);
    const pending: string[] = [];
    const cached = new Map<string, InviteCodeInfo>();
    for (const host of hosts) {
      const entry = cache.current.get(host.Host);
      if (!host.SSL) cached.set(host.Host, unavailable);
      else if (entry && entry.expiresAt > Date.now()) cached.set(host.Host, entry.info);
      else pending.push(host.Host);
    }
    setResults(cached);

    async function checkHosts(): Promise<void> {
      while (pending.length && !controller.signal.aborted) {
        const hostname = pending.pop();
        if (!hostname) return;
        let info = unavailable;
        try {
          const response = await fetch(`${RELAY_HOST}/admin/pds/inviteCodes?${new URLSearchParams({ host: hostname })}`, {
            headers: { Authorization: `Basic ${btoa(`admin:${adminToken}`)}` },
            signal: controller.signal,
          });
          if (response.ok) info = await response.json();
        } catch {
          if (controller.signal.aborted) return;
        }
        if (controller.signal.aborted) return;
        const ttl = info.inviteCodeCheckStatus === "unavailable" ? 60_000 : 300_000;
        cache.current.set(hostname, { info, expiresAt: Date.now() + ttl });
        setResults((previous) => new Map(previous).set(hostname, info));
      }
    }

    // Keep slow or offline PDSs from blocking the list or flooding the relay.
    const workers = Math.min(4, pending.length);
    for (let i = 0; i < workers; i++) void checkHosts();
    return () => controller.abort();
  }, [adminToken, list, pageNum, pageSize]);

  return results;
}
