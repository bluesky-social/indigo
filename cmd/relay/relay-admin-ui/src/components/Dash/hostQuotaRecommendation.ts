import type { InviteCodeInfo } from "./useInviteCodeInfo";

export interface AccountStatusSnapshot {
  accountRows: number;
  local: Record<string, number>;
  upstream: Record<string, number>;
}

type HostQuotaRecommendationInput = Pick<InviteCodeInfo, "inviteCodeRequired" | "inviteCodeCheckStatus"> & {
  host: { status: string; accountCount: number; accountLimit: number };
  accountStatus?: AccountStatusSnapshot | null;
};

interface HostQuotaRecommendation {
  action: "Hold" | "Investigate" | "Consider increase";
  reasons: string[];
}

export function recommendHostQuotaAction({
  host, accountStatus, inviteCodeCheckStatus, inviteCodeRequired,
}: HostQuotaRecommendationInput): HostQuotaRecommendation {
  if (host.status === "banned") {
    return { action: "Hold", reasons: ["The host is blocked by this relay."] };
  }

  const reviewReasons: string[] = [];
  if (!accountStatus) {
    reviewReasons.push("The account status snapshot is unavailable.");
  } else if (accountStatus.accountRows === 0) {
    reviewReasons.push("This relay has no account rows for this host to review.");
  } else {
    const breakdowns = [
      ["Relay-local", accountStatus.local],
      ["Last recorded upstream", accountStatus.upstream],
    ] as const;
    for (const [label, counts] of breakdowns) {
      const suspended = counts.suspended ?? 0;
      const takendown = counts.takendown ?? 0;
      if (suspended > 0) reviewReasons.push(`${label} status: ${suspended.toLocaleString()} marked suspended.`);
      if (takendown > 0) reviewReasons.push(`${label} status: ${takendown.toLocaleString()} marked taken down.`);
    }
    if ((accountStatus.local.other ?? 0) > 0 || (accountStatus.upstream.other ?? 0) > 0) {
      reviewReasons.push("The account snapshot includes unclassified statuses in the Other bucket.");
    }
  }

  if (inviteCodeCheckStatus === "not_reported") {
    reviewReasons.push("The host did not report whether invite codes are required.");
  } else if (inviteCodeCheckStatus !== "reported" || typeof inviteCodeRequired !== "boolean") {
    reviewReasons.push("The host's invite-code requirement is unavailable.");
  }
  if (reviewReasons.length > 0) return { action: "Investigate", reasons: reviewReasons };

  // Use current count and limit, not a possibly stale warning or historical sample.
  const { accountCount, accountLimit } = host;
  if (accountLimit <= 0) {
    return { action: "Hold", reasons: ["There is no positive account limit to assess quota pressure."] };
  }
  const usage = `${accountCount.toLocaleString()} of ${accountLimit.toLocaleString()} accounts`;
  if (accountCount < accountLimit) {
    return { action: "Hold", reasons: [`Current quota still has headroom (${usage}).`] };
  }
  if (inviteCodeRequired !== true) {
    return { action: "Hold", reasons: [`Quota is at or over the limit (${usage}), but the host reports that invite codes are not required.`] };
  }
  return {
    action: "Consider increase",
    reasons: [
      `Current quota is at or over the limit (${usage}).`,
      "The host reports that it requires invite codes.",
      "The relay-local and last recorded upstream statuses show no recorded suspensions or takedowns.",
    ],
  };
}
