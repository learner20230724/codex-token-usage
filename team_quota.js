const quotaSection = document.getElementById('quota-section');
const quotaList = document.getElementById('quota');
const quotaSource = 'https://chatgpt.com/backend-api';
const quotaEndpoints = {
  usage: quotaSource + '/wham/usage',
  resetCredits: quotaSource + '/wham/rate-limit-reset-credits',
  subscription: quotaSource + '/subscriptions'
};
let teamQuotaController;

function hideTeamQuota() {
  teamQuotaController?.abort();
  quotaSection.hidden = true;
  quotaList.replaceChildren();
}

async function readQuotaSource(url, account, key, signal, extraHeaders = {}) {
  // The management bridge accepts a POST envelope. All upstream requests here are GET.
  const header = {Authorization: 'Bearer $TOKEN$', Accept: 'application/json', ...extraHeaders};
  if (account.account_id) header['Chatgpt-Account-Id'] = account.account_id;
  try {
    const response = await fetch('/v8/management/requests/api-call', {
      method: 'POST',
      headers: {...teamHeaders(key), 'Content-Type': 'application/json'},
      signal: AbortSignal.any([signal, AbortSignal.timeout(6500)]),
      body: JSON.stringify({authIndex: account.auth_index, method: 'GET', url, header})
    });
    if (!response.ok) return null;
    const result = await response.json();
    if (result.status_code < 200 || result.status_code >= 300 || !result.status_code) return null;
    const body = typeof result.body === 'string' ? JSON.parse(result.body) : result.body;
    return body && typeof body === 'object' && !Array.isArray(body) ? body : null;
  } catch {
    return null;
  }
}

function quotaNumber(value) {
  if (typeof value !== 'number' && (typeof value !== 'string' || !value.trim())) return null;
  const numeric = Number(value);
  return Number.isFinite(numeric) ? numeric : null;
}

function quotaInstant(value) {
  const numeric = quotaNumber(value);
  if (numeric !== null) {
    const seconds = numeric >= 1e12 ? numeric / 1000 : numeric;
    return seconds > 0 && seconds < 8.64e12 ? seconds : null;
  }
  const milliseconds = typeof value === 'string' ? Date.parse(value) : NaN;
  return Number.isFinite(milliseconds) && milliseconds > 0 ? milliseconds / 1000 : null;
}

function quotaDate(seconds, now) {
  const time = node('time', formatDate(seconds));
  time.dateTime = new Date(seconds * 1000).toISOString();
  const delta = seconds - now;
  const magnitude = Math.abs(delta);
  const suffix = delta < 0 ? '前' : '后';
  if (magnitude >= 86400) time.append(' · ' + Math.floor(magnitude / 86400) + ' 天' + suffix);
  else if (magnitude >= 3600) time.append(' · ' + Math.floor(magnitude / 3600) + ' 小时' + suffix);
  else time.append(' · ' + Math.max(1, Math.floor(magnitude / 60)) + ' 分钟' + suffix);
  return time;
}

function quotaPlanLabel(value) {
  const labels = {
    pro: 'Pro 200', pro_lite: 'Pro 100', prolite: 'Pro 100', pro_max: 'Pro 500', promax: 'Pro 500',
    plus: 'Plus', team: '团队版', free: '免费版', business: '商业版', self_serve_business_prolite: '商业高级版',
    enterprise: '企业版', edu: '教育版'
  };
  if (typeof value !== 'string') return '';
  const key = value.trim().toLowerCase().replaceAll('-', '_');
  return Object.hasOwn(labels, key) ? labels[key] : '';
}

function quotaLiveWindows(usage, now) {
  const rate = usage?.rate_limit ?? usage?.rateLimit;
  if (!rate) return [];
  const windows = [rate.primary_window ?? rate.primaryWindow, rate.secondary_window ?? rate.secondaryWindow];
  return windows.flatMap((raw, index) => {
    if (!raw || typeof raw !== 'object') return [];
    let reset = quotaInstant(raw.reset_at ?? raw.resetAt);
    const after = quotaNumber(raw.reset_after_seconds ?? raw.resetAfterSeconds);
    if (!reset && after !== null && after > 0) reset = now + after;
    const duration = quotaNumber(raw.limit_window_seconds ?? raw.limitWindowSeconds);
    const rawUsed = quotaNumber(raw.used_percent ?? raw.usedPercent);
    const blocked = rate.limit_reached === true || rate.limitReached === true || rate.allowed === false;
    const used = rawUsed ?? (blocked && reset ? 100 : null);
    const remaining = used === null ? null : Math.max(0, Math.min(100, 100 - used));
    const resetAt = reset !== null && reset > now ? reset : null;
    if (!resetAt && (reset !== null || remaining === null)) return [];
    return [{kind: index ? 'secondary' : 'primary', duration_seconds: duration > 0 ? duration : null, remaining_percent: remaining, reset_at: resetAt}];
  });
}

function quotaWindowName(quota) {
  const seconds = quota.duration_seconds;
  if (seconds === 7 * 86400) return '周限额';
  if (seconds >= 25 * 86400 && seconds <= 35 * 86400) return '月限额';
  if (!seconds) return 'Codex 限额';
  if (seconds % 86400 === 0) return (seconds / 86400) + ' 天限额';
  if (seconds % 3600 === 0) return (seconds / 3600) + ' 小时限额';
  if (seconds % 60 === 0) return (seconds / 60) + ' 分钟限额';
  return seconds + ' 秒限额';
}

function availableResetCredits(usage, details, now) {
  const usageCredits = usage?.rate_limit_reset_credits ?? usage?.rateLimitResetCredits;
  const credits = Array.isArray(details?.credits) ? details.credits : [];
  const dates = credits.flatMap(credit => {
    if ((credit?.reset_type ?? credit?.resetType) !== 'codex_rate_limits' || credit.status !== 'available') return [];
    const expires = quotaInstant(credit.expires_at ?? credit.expiresAt);
    return expires && expires > now ? [expires] : [];
  }).sort((left, right) => left - right);
  const count = quotaNumber(details?.available_count ?? details?.availableCount) ??
    (dates.length || quotaNumber(usageCredits?.available_count ?? usageCredits?.availableCount));
  return {count: Number.isSafeInteger(count) && count >= 0 ? count : null, dates};
}

function renderTeamQuota(account, usage, subscription, details) {
  quotaList.replaceChildren();
  if (account.state !== 'available') {
    const empty = account.state === 'multiple_accounts' ? '检测到多个 Codex 账号，无法确定共享账号。' : '暂无可显示额度的 Codex 账号。';
    quotaList.append(node('p', empty, 'quota-note'));
    return;
  }
  const now = Date.now() / 1000;
  const plan = quotaPlanLabel(usage?.plan_type ?? usage?.planType ?? account.plan_type);
  const renewal = quotaInstant(subscription?.active_until ?? subscription?.activeUntil);
  const points = quotaNumber(usage?.credits?.balance);
  const credits = availableResetCredits(usage, details, now);
  const meta = node('dl', undefined, 'account-meta');
  const row = (label, value) => {
    const item = node('div');
    const definition = node('dd');
    definition.append(value);
    item.append(node('dt', label), definition);
    meta.append(item);
  };
  row('套餐', plan ? node('span', plan, 'plan-badge') : '暂无数据');
  row('续期时间', renewal ? quotaDate(renewal, now) : '暂无数据');
  row('点数余额', usage?.credits?.unlimited === true ? '不限额' : points !== null && points >= 0 ? number.format(points) : '暂无数据');
  row('可用主动重置次数', credits.count === null ? '暂无数据' : credits.count + ' 次');
  quotaList.append(meta);
  if (credits.dates.length) {
    quotaList.append(node('p', '主动重置机会到期时间', 'quota-note'));
    const dates = node('ol', undefined, 'credit-dates');
    credits.dates.forEach((date, index) => {
      const line = node('li', undefined, 'credit-row');
      line.append(node('span', '第 ' + (index + 1) + ' 次'), quotaDate(date, now));
      dates.append(line);
    });
    quotaList.append(dates);
  }
  const live = quotaLiveWindows(usage, now);
  const windows = live.length ? live : (account.windows || []).filter(quota => !quota.reset_at || quota.reset_at > now);
  for (const quota of windows) {
    const label = quotaWindowName(quota);
    const block = node('div', undefined, 'quota-limit');
    const line = node('div', undefined, 'limit-title');
    const data = node('strong', quota.remaining_percent == null ? '剩余未知' : '剩余 ' + percent(quota.remaining_percent));
    if (quota.reset_at) {
      const when = quotaDate(quota.reset_at, now);
      when.setAttribute('aria-label', '自然刷新时间 ' + when.textContent);
      data.append(' · ', when);
    }
    line.append(node('span', label), data);
    block.append(line);
    if (quota.remaining_percent != null) {
      const track = node('div', undefined, 'quota-track');
      const fill = node('span');
      fill.style.width = quota.remaining_percent + '%';
      track.setAttribute('role', 'meter');
      track.setAttribute('aria-label', label + '剩余比例');
      track.setAttribute('aria-valuemin', '0');
      track.setAttribute('aria-valuemax', '100');
      track.setAttribute('aria-valuenow', String(quota.remaining_percent));
      track.append(fill);
      block.append(track);
    }
    quotaList.append(block);
  }
  if (!windows.length) quotaList.append(node('p', '暂无有效限额记录。', 'quota-note'));
  else if (!live.length) {
    const observed = Math.max(...windows.map(window => window.observed_at || 0));
    if (observed) quotaList.append(node('p', '上次额度记录 ' + formatDate(observed), 'quota-note'));
  }
}

async function loadTeamQuota() {
  teamQuotaController?.abort();
  const key = currentTeamKey();
  if (!key) {
    hideTeamQuota();
    return;
  }
  const controller = new AbortController();
  teamQuotaController = controller;
  try {
    const res = await fetch('__TEAM_QUOTA_API__', {headers: teamHeaders(key), signal: controller.signal});
    if (controller.signal.aborted) return;
    if (res.status === 401 || res.status === 403) {
      hideTeamQuota();
      return;
    }
    if (!res.ok) throw new Error();
    const account = await res.json();
    if (controller.signal.aborted) return;
    quotaSection.hidden = false;
    if (!quotaList.childElementCount) quotaList.append(node('p', '正在读取账号额度…', 'quota-note'));
    let usage = null;
    let subscription = null;
    let credits = null;
    if (account.auth_index) {
      const read = (url, headers) => readQuotaSource(url, account, key, controller.signal, headers);
      [usage, subscription, credits] = await Promise.all([
        read(quotaEndpoints.usage),
        account.account_id ? read(quotaEndpoints.subscription + '?account_id=' + encodeURIComponent(account.account_id)) : null,
        read(quotaEndpoints.resetCredits, {'OpenAI-Beta': 'codex-1', Originator: 'Codex Desktop'})
      ]);
    }
    if (!controller.signal.aborted) renderTeamQuota(account, usage, subscription, credits);
  } catch {
    if (controller.signal.aborted) return;
    quotaSection.hidden = false;
    quotaList.replaceChildren(node('p', '暂时无法读取额度，请稍后更新数据。', 'quota-note'));
  }
}
