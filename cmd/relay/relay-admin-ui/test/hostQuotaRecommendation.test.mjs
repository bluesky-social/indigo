import assert from "node:assert/strict";
import { test } from "node:test";
import { recommendHostQuotaAction } from "../src/components/Dash/hostQuotaRecommendation.ts";

const detailAtLimit = {
  host: {
    hostname: "pds.example",
    status: "active",
    createdAt: "2026-01-01T00:00:00Z",
    accountCount: 100,
    accountLimit: 100,
    accountLimitAlertState: "warning",
    accountLimitAlertsSilenced: false,
    accountLimitAlertSentAt: "2026-01-02T00:00:00Z",
  },
  quotaHistory: [{ sampledAt: "2026-01-02T00:00:00Z", accountCount: 100, accountLimit: 100 }],
  accountStatus: { accountRows: 102, local: { active: 100, "host-throttled": 2 }, upstream: { active: 100, deactivated: 2 } },
  eventLimits: { perSecond: 50, perHour: 2600, perDay: 21000, subscribed: true },
  inviteCodeRequired: true,
  inviteCodeCheckStatus: "reported",
  inviteCodeCheckedAt: "2026-01-02T00:00:00Z",
};

test("blocked host takes precedence over pressure, flags, and missing evidence", () => {
  const result = recommendHostQuotaAction({
    ...detailAtLimit,
    host: { ...detailAtLimit.host, status: "banned" },
    accountStatus: { ...detailAtLimit.accountStatus, local: { active: 101, takendown: 1 } },
    inviteCodeRequired: null,
    inviteCodeCheckStatus: "unavailable",
  });
  assert.equal(result.action, "Hold");
  assert.match(result.reasons.join(" "), /blocked by this relay/i);
});

for (const [source, label] of [["local", /relay-local/i], ["upstream", /last recorded upstream/i]]) {
  for (const [status, flag] of [["suspended", /suspended/i], ["takendown", /taken down/i]]) {
    test(`investigate even one ${source} ${status} flag`, () => {
      const result = recommendHostQuotaAction({
        ...detailAtLimit,
        accountStatus: { ...detailAtLimit.accountStatus, [source]: { active: 101, [status]: 1 } },
      });
      assert.equal(result.action, "Investigate");
      assert.ok(result.reasons.some((reason) => label.test(reason) && flag.test(reason) && /\b1\b/.test(reason)));
    });
  }
}

test("headroom does not suppress moderation indicators or missing evidence", () => {
  const result = recommendHostQuotaAction({
    ...detailAtLimit,
    host: { ...detailAtLimit.host, accountCount: 20 },
    accountStatus: { accountRows: 22, local: { active: 21, takendown: 1 }, upstream: { active: 21, suspended: 1 } },
    inviteCodeRequired: null,
    inviteCodeCheckStatus: "unavailable",
  });
  assert.equal(result.action, "Investigate");
  assert.ok(result.reasons.some((reason) => /relay-local.*1.*taken down/i.test(reason)));
  assert.ok(result.reasons.some((reason) => /upstream.*1.*suspended/i.test(reason)));
  assert.ok(result.reasons.some((reason) => /invite-code.*unavailable/i.test(reason)));
});

for (const [state, reason] of [["not_reported", /did not report/i], ["unavailable", /unavailable/i]]) {
  test(`investigate when invite-code status is ${state}`, () => {
    const result = recommendHostQuotaAction({ ...detailAtLimit, inviteCodeRequired: null, inviteCodeCheckStatus: state });
    assert.equal(result.action, "Investigate");
    assert.match(result.reasons.join(" "), reason);
  });
}

for (const [name, accountStatus, reason] of [
  ["snapshot is missing", undefined, /account status snapshot is unavailable/i],
  ["snapshot has no account rows", { accountRows: 0, local: {}, upstream: {} }, /no account rows/i],
  ["snapshot includes unclassified statuses", { accountRows: 1, local: { active: 1 }, upstream: { other: 1 } }, /unclassified/i],
]) {
  test(`investigate when ${name}`, () => {
    const result = recommendHostQuotaAction({ ...detailAtLimit, accountStatus });
    assert.equal(result.action, "Investigate");
    assert.match(result.reasons.join(" "), reason);
  });
}

for (const accountCount of [100, 101]) {
  test(`consider increase when quota is ${accountCount === 100 ? "met" : "exceeded"}, invites are required, and no flags are known`, () => {
    const result = recommendHostQuotaAction({ ...detailAtLimit, host: { ...detailAtLimit.host, accountCount } });
    assert.equal(result.action, "Consider increase");
    assert.match(result.reasons.join(" "), new RegExp(`${accountCount}.*100`));
    assert.match(result.reasons.join(" "), /requires invite codes/i);
    assert.match(result.reasons.join(" "), /no recorded suspensions or takedowns/i);
  });
}

test("hold under pressure when invites are not required", () => {
  const result = recommendHostQuotaAction({ ...detailAtLimit, inviteCodeRequired: false });
  assert.equal(result.action, "Hold");
  assert.match(result.reasons.join(" "), /invite codes are not required/i);
});

test("hold when current count has headroom, even with an old warning and a full historical sample", () => {
  const result = recommendHostQuotaAction({ ...detailAtLimit, host: { ...detailAtLimit.host, accountCount: 99 } });
  assert.equal(result.action, "Hold");
  assert.match(result.reasons.join(" "), /headroom/i);
});

test("hold when no positive quota exists for assessing pressure", () => {
  const result = recommendHostQuotaAction({ ...detailAtLimit, host: { ...detailAtLimit.host, accountLimit: 0 } });
  assert.equal(result.action, "Hold");
  assert.match(result.reasons.join(" "), /no positive account limit/i);
});
