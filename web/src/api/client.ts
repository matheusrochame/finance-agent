import type {
  AuditPage,
  DataQualityResponse,
  EvalResponse,
  OverviewReport,
  QuarantinePage,
} from '../types/reports';

const API_BASE = '/api/reports';

async function getJSON<T>(url: string, signal?: AbortSignal): Promise<T> {
  const res = await fetch(url, { signal, headers: { Accept: 'application/json' } });
  if (!res.ok) {
    const text = await res.text().catch(() => '');
    throw new Error(`Não foi possível carregar os dados (HTTP ${res.status}${text ? ` — ${text}` : ''})`);
  }
  return (await res.json()) as T;
}

export async function fetchHealth(signal?: AbortSignal): Promise<boolean> {
  try {
    const res = await fetch('/healthz', { signal });
    return res.ok;
  } catch {
    return false;
  }
}

export function fetchOverview(signal?: AbortSignal): Promise<OverviewReport> {
  return getJSON<OverviewReport>(`${API_BASE}/overview`, signal);
}

export function fetchDataQuality(signal?: AbortSignal): Promise<DataQualityResponse> {
  return getJSON<DataQualityResponse>(`${API_BASE}/data-quality`, signal);
}

export function fetchQuarantine(
  params: { reason?: string; format?: string; q?: string; limit?: number; offset?: number },
  signal?: AbortSignal,
): Promise<QuarantinePage> {
  const sp = new URLSearchParams();
  if (params.reason) sp.set('reason', params.reason);
  if (params.format) sp.set('format', params.format);
  if (params.q) sp.set('q', params.q);
  sp.set('limit', String(params.limit ?? 25));
  sp.set('offset', String(params.offset ?? 0));
  return getJSON<QuarantinePage>(`${API_BASE}/quarantine?${sp.toString()}`, signal);
}

export function fetchAuditEvents(
  params: {
    acao?: string;
    canal?: string;
    seguranca?: string;
    qualidade?: string;
    q?: string;
    limit?: number;
    offset?: number;
  },
  signal?: AbortSignal,
): Promise<AuditPage> {
  const sp = new URLSearchParams();
  if (params.acao) sp.set('acao', params.acao);
  if (params.canal) sp.set('canal', params.canal);
  if (params.seguranca) sp.set('seguranca', params.seguranca);
  if (params.qualidade) sp.set('qualidade', params.qualidade);
  if (params.q) sp.set('q', params.q);
  sp.set('limit', String(params.limit ?? 25));
  sp.set('offset', String(params.offset ?? 0));
  return getJSON<AuditPage>(`${API_BASE}/audit-events?${sp.toString()}`, signal);
}

export function fetchEval(signal?: AbortSignal): Promise<EvalResponse> {
  return getJSON<EvalResponse>(`${API_BASE}/eval`, signal);
}

export function downloadJSON(filename: string, data: unknown): void {
  const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}
