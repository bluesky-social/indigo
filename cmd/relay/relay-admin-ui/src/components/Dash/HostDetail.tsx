import { useEffect, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { RELAY_HOST } from "../../constants";
import ChangeAccountLimit from "./ChangeAccountLimit";
import { recommendHostQuotaAction, type AccountStatusSnapshot } from "./hostQuotaRecommendation";
import type { InviteCodeInfo } from "./useInviteCodeInfo";

interface QuotaSample {
  sampledAt: string;
  observedAt?: string;
  accountCount: number;
  accountLimit: number;
}

interface Detail extends InviteCodeInfo {
  host: {
    hostname: string;
    status: string;
    createdAt: string;
    accountCount: number;
    accountLimit: number;
    accountLimitAlertState: string;
    accountLimitAlertsSilenced: boolean;
    accountLimitAlertSentAt?: string;
  };
  quotaHistory: QuotaSample[];
  accountStatus?: AccountStatusSnapshot | null;
  recommendation?: ReturnType<typeof recommendHostQuotaAction>;
  eventLimits: {
    perSecond: number;
    perHour: number;
    perDay: number;
    subscribed: boolean;
  };
}

const dateTime = (time: string): string => new Date(time).toLocaleString();
const number = (value: number): string => value.toLocaleString();
const hourMs = 60 * 60 * 1000;
const sampleTime = (sample: QuotaSample): number => Date.parse(sample.observedAt ?? sample.sampledAt);
const sampleTimeLabel = (sample: QuotaSample): string => sample.observedAt
  ? dateTime(sample.observedAt)
  : `Hour of ${dateTime(sample.sampledAt)}`;

function QuotaHistory({ samples }: { samples: QuotaSample[] }): JSX.Element {
  if (samples.length < 2) {
    return <p>Collecting history. The trend appears after two hourly samples.</p>;
  }
  const first = samples[0];
  const last = samples[samples.length - 1];
  const start = sampleTime(first);
  const span = sampleTime(last) - start;
  const max = Math.max(4, ...samples.map((sample) => Math.max(sample.accountCount, sample.accountLimit)));
  const magnitude = 10 ** Math.floor(Math.log10(max / 4));
  const tickStep = Math.ceil(max / 4 / magnitude) * magnitude;
  const countTicks = [0, tickStep, 2 * tickStep, 3 * tickStep, 4 * tickStep];
  const timeTicks = [start, start + span / 2, start + span];
  const x = (time: number): number => 72 + (time - start) / span * 496;
  const y = (count: number): number => 164 - count / (4 * tickStep) * 136;
  const line = (field: "accountCount" | "accountLimit"): string => samples.map((sample, index) => {
    const gap = index === 0 || Date.parse(sample.sampledAt) - Date.parse(samples[index - 1].sampledAt) > hourMs;
    return `${gap ? "M" : "L"} ${x(sampleTime(sample))} ${y(sample[field])}`;
  }).join(" ");
  const change = last.accountCount - first.accountCount;

  return (
    <>
      <p className="text-sm text-gray-600">
        Net count change: {change > 0 ? "+" : ""}{number(change)} from {sampleTimeLabel(first)} to {sampleTimeLabel(last)}.
      </p>
      <svg viewBox="0 0 600 218" className="mt-3 w-full" role="img" aria-label="Relay account count and quota limit by local date and time. Exact values are in the hourly samples table.">
        <g fill="#475569" fontSize="12">
          <text x="72" y="16" fontWeight="600">Accounts</text>
          {countTicks.map((count) => (
            <g key={count}>
              <line x1="72" x2="568" y1={y(count)} y2={y(count)} stroke={count === 0 ? "#94a3b8" : "#e2e8f0"} />
              <text x="64" y={y(count)} textAnchor="end" dominantBaseline="middle">{number(count)}</text>
            </g>
          ))}
          {timeTicks.map((time, index) => (
            <g key={time}>
              <line x1={x(time)} x2={x(time)} y1="164" y2="169" stroke="#94a3b8" />
              <text x={x(time)} y="184" textAnchor={index === 0 ? "start" : index === timeTicks.length - 1 ? "end" : "middle"}>
                {new Date(time).toLocaleString(undefined, { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" })}
              </text>
            </g>
          ))}
          <text x="320" y="207" textAnchor="middle" fontWeight="600">Observation time (local)</text>
        </g>
        <line x1="72" x2="72" y1="28" y2="164" stroke="#94a3b8" />
        <path d={line("accountLimit")} fill="none" stroke="#475569" strokeWidth="2" strokeDasharray="5 4" />
        <path d={line("accountCount")} fill="none" stroke="#4338ca" strokeWidth="2" />
        {samples.map((sample) => (
          <g key={sample.sampledAt}>
            <title>{`${sampleTimeLabel(sample)}: ${number(sample.accountCount)} of ${number(sample.accountLimit)} accounts`}</title>
            <circle cx={x(sampleTime(sample))} cy={y(sample.accountLimit)} r="3" fill="#475569" />
            <circle cx={x(sampleTime(sample))} cy={y(sample.accountCount)} r="3" fill="#4338ca" />
          </g>
        ))}
      </svg>
      <p className="text-sm text-gray-600">Solid: account count. Dashed: quota limit. Gaps indicate missing samples.</p>
      <details className="mt-3">
        <summary className="cursor-pointer text-indigo-700">View hourly samples</summary>
        <table className="mt-2 text-sm">
          <thead><tr><th scope="col" className="pr-4 text-left">Observed (local)</th><th scope="col" className="pr-4 text-right">Count</th><th scope="col" className="text-right">Limit</th></tr></thead>
          <tbody>{[...samples].reverse().map((sample) => (
            <tr key={sample.sampledAt}>
              <td className="pr-4">{sampleTimeLabel(sample)}</td>
              <td className="pr-4 text-right">{number(sample.accountCount)}</td>
              <td className="text-right">{number(sample.accountLimit)}</td>
            </tr>
          ))}</tbody>
        </table>
      </details>
    </>
  );
}

function HostQuotaAdvisory({ detail }: { detail: Detail }): JSX.Element {
  // Older relay servers do not return the same recommendation they send to Slack.
  const { action, reasons } = detail.recommendation ?? recommendHostQuotaAction(detail);
  return (
    <section className="space-y-2 rounded-lg border p-4">
      <h2 className="text-lg font-semibold">Recommended action: {action}</h2>
      <ul className="list-disc pl-5">
        {reasons.map((reason) => <li key={reason}>{reason}</li>)}
      </ul>
      <p className="text-sm text-gray-600">
        Advisory only. This snapshot covers accounts known to this relay; upstream statuses may lag, and invite requirements are host-reported. Suspensions and takedowns are review indicators, not abuse verdicts. The snapshot does not measure growth or predict demand.
      </p>
    </section>
  );
}

function AccountStatusBreakdown({ snapshot }: { snapshot: AccountStatusSnapshot }): JSX.Element {
  const { accountRows, local, upstream } = snapshot;
  const breakdowns = [
    { label: "Relay-local status", counts: local },
    { label: "Last recorded upstream status", counts: upstream },
  ];
  const statusLabels: Record<string, string> = {
    takendown: "Taken down",
    "host-throttled": "Host-throttled",
  };
  return (
    <section className="space-y-2 rounded-lg border p-4">
      <h2 className="text-lg font-semibold">Account status — current snapshot</h2>
      <p className="text-sm text-gray-600">
        Based on {number(accountRows)} account rows stored by this relay for this host, not the quota count. Each account appears once in each breakdown.
      </p>
      {accountRows === 0 ? <p>No account rows recorded for this host.</p> : (
        <div className="grid gap-4 sm:grid-cols-2">
          {breakdowns.map(({ label, counts }) => (
            <table key={label} className="text-sm">
              <caption className="text-left font-medium">{label}</caption>
              <thead><tr><th scope="col" className="text-left">Status</th><th scope="col" className="text-right">Count</th><th scope="col" className="text-right">Share</th></tr></thead>
              <tbody>{Object.entries(counts).sort(([a], [b]) => a.localeCompare(b)).map(([status, count]) => (
                <tr key={status}>
                  <th scope="row" className="text-left font-normal capitalize">{statusLabels[status] ?? status}</th>
                  <td className="text-right">{number(count)}</td>
                  <td className="text-right">{(100 * count / accountRows).toFixed(1)}%</td>
                </tr>
              ))}</tbody>
            </table>
          ))}
        </div>
      )}
    </section>
  );
}

export default function HostDetail(): JSX.Element {
  const { hostname = "" } = useParams();
  return <HostDetailView key={hostname} hostname={hostname} />;
}

function HostDetailView({ hostname }: { hostname: string }): JSX.Element {
  const navigate = useNavigate();
  const [detail, setDetail] = useState<Detail | null>(null);
  const [error, setError] = useState("");
  const [limitChanges, setLimitChanges] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    const token = localStorage.getItem("admin_route_token");
    setDetail(null);
    setError("");
    fetch(`${RELAY_HOST}/admin/pds/detail?${new URLSearchParams({ host: hostname })}`, {
      headers: { Authorization: `Basic ${btoa(`admin:${token}`)}` },
      signal: controller.signal,
    }).then(async (response) => {
      if (response.status === 401) {
        localStorage.removeItem("admin_route_token");
        navigate("/login", { replace: true, state: { returnTo: `/pds/${encodeURIComponent(hostname)}` } });
        return;
      }
      if (!response.ok) {
        throw new Error(response.status === 404 ? "PDS host not found on this relay." : `Could not load host details (HTTP ${response.status}).`);
      }
      const data: Detail = await response.json();
      if (!controller.signal.aborted) setDetail(data);
    }).catch((failure: unknown) => {
      if (!controller.signal.aborted) setError(failure instanceof Error ? failure.message : "Could not load host details.");
    });
    return () => controller.abort();
  }, [hostname, navigate, limitChanges]);

  const host = detail?.host;
  const percent = host && host.accountLimit > 0 ? `${(100 * host.accountCount / host.accountLimit).toFixed(1)}% used` : "No positive limit";
  const inviteStatus = detail?.inviteCodeRequired === true ? "Required" : detail?.inviteCodeRequired === false ? "Not required" : detail?.inviteCodeCheckStatus === "not_reported" ? "Unknown (not reported)" : "Unknown (lookup unavailable)";

  return (
    <div className="space-y-5">
      <Link to="/" className="text-indigo-700 hover:underline">Back to PDS list</Link>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="break-all text-2xl font-semibold">{hostname}</h1>
        {host && <ChangeAccountLimit
          hostname={host.hostname}
          currentLimit={host.accountLimit}
          onChanged={() => {
            setDetail(null);
            setLimitChanges((changes) => changes + 1);
          }}
        />}
      </div>
      {limitChanges > 0 && <p role="status" className="text-green-700">Account limit changed.</p>}
      {error && <p role="alert" className="text-red-700">{error}</p>}
      {!error && !host && <p role="status">Loading host details…</p>}
      {host && detail && <>
        <dl className="grid gap-4 rounded-lg border p-4 sm:grid-cols-2 lg:grid-cols-4">
          <div><dt className="font-medium">Relay quota</dt><dd>{number(host.accountCount)} / {number(host.accountLimit)} ({percent})</dd></div>
          <div><dt className="font-medium">Remaining headroom</dt><dd>{host.accountLimit > 0 ? number(Math.max(0, host.accountLimit - host.accountCount)) : "Unavailable"}</dd></div>
          <div><dt className="font-medium">Relay status</dt><dd>{host.status}</dd><dd className="text-sm text-gray-600">Listed {dateTime(host.createdAt)}</dd></div>
          <div><dt className="font-medium">Invite codes (host-reported)</dt><dd>{inviteStatus}</dd>{detail.inviteCodeCheckedAt && <dd className="text-sm text-gray-600">Checked {dateTime(detail.inviteCodeCheckedAt)}</dd>}</div>
          <div><dt className="font-medium">Quota alert state</dt><dd>{host.accountLimitAlertsSilenced ? "Silenced" : host.accountLimitAlertState || "No alert state"}</dd><dd className="text-sm text-gray-600">{host.accountLimitAlertSentAt ? `Last recorded ${dateTime(host.accountLimitAlertSentAt)}` : "No recorded alert"}</dd></div>
        </dl>
        <HostQuotaAdvisory detail={detail} />
        {detail.accountStatus && <AccountStatusBreakdown snapshot={detail.accountStatus} />}
        <section className="space-y-2 rounded-lg border p-4">
          <h2 className="text-lg font-semibold">Firehose event limits</h2>
          <p className="text-sm text-gray-600">
            {detail.eventLimits.subscribed ? "Current subscription limits" : "Configured limits for the next subscription"}
          </p>
          <dl className="grid gap-3 sm:grid-cols-3">
            <div><dt className="font-medium">Per second</dt><dd>{number(detail.eventLimits.perSecond)}</dd></div>
            <div><dt className="font-medium">Per hour</dt><dd>{number(detail.eventLimits.perHour)}</dd></div>
            <div><dt className="font-medium">Per day</dt><dd>{number(detail.eventLimits.perDay)}</dd></div>
          </dl>
        </section>
        <section className="space-y-2 rounded-lg border p-4">
          <h2 className="text-lg font-semibold">Relay quota usage over time</h2>
          <p className="text-sm text-gray-600">Hourly snapshots, retained for seven days. Count changes can include host moves and accounts newly observed by this relay.</p>
          <QuotaHistory samples={detail.quotaHistory} />
        </section>
      </>}
    </div>
  );
}
