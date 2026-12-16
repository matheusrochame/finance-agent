import type {
  AuditPage,
  ConversationSession,
  DataQualityResponse,
  DecisionOutput,
  EvalResponse,
  OverviewReport,
  QuarantinePage,
  Requester,
  SimulatedTurnResult,
} from '../types/reports';

const API_BASE = '/api/reports';

async function getJSON<T>(url: string, signal?: AbortSignal): Promise<T> {
  const res = await fetch(url, { signal, headers: { Accept: 'application/json' } });
  if (!res.ok) {
    const text = await res.text().catch(() => '');
    throw new Error(`HTTP ${res.status}: ${text || res.statusText}`);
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
    thread_id?: string;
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
  if (params.thread_id) sp.set('thread_id', params.thread_id);
  if (params.q) sp.set('q', params.q);
  sp.set('limit', String(params.limit ?? 25));
  sp.set('offset', String(params.offset ?? 0));
  return getJSON<AuditPage>(`${API_BASE}/audit-events?${sp.toString()}`, signal);
}

export function fetchEval(signal?: AbortSignal): Promise<EvalResponse> {
  return getJSON<EvalResponse>(`${API_BASE}/eval`, signal);
}

export async function fetchRequesters(signal?: AbortSignal): Promise<Requester[]> {
  const res = await getJSON<{ items: Requester[] }>(`${API_BASE}/requesters`, signal);
  return res.items ?? [];
}

export async function fetchConversation(
  threadId: string,
  signal?: AbortSignal,
): Promise<ConversationSession | null> {
  const res = await fetch(`/api/conversations/${encodeURIComponent(threadId)}`, {
    signal,
    headers: { Accept: 'application/json' },
  });
  if (res.status === 404) return null;
  if (!res.ok) {
    const text = await res.text().catch(() => '');
    throw new Error(`HTTP ${res.status}: ${text || res.statusText}`);
  }
  return (await res.json()) as ConversationSession;
}

export async function sendSimulatedTurn(params: {
  canal: 'slack' | 'csv' | 'email';
  id_pedido: string;
  thread_id: string;
  requester: { nome: string; area: string; email: string; id_slack: string };
  message: string;
  timestampISO?: string;
}): Promise<SimulatedTurnResult> {
  const now = params.timestampISO ? new Date(params.timestampISO) : new Date();
  let endpoint = '/api/ingest/slack';
  let body: Record<string, unknown>;

  if (params.canal === 'slack') {
    endpoint = '/api/ingest/slack';
    body = {
      pedido_id: params.id_pedido,
      thread_id: params.thread_id,
      thread_ts: params.thread_id,
      user: params.requester.id_slack || params.requester.email,
      user_name: params.requester.nome,
      ts: (now.getTime() / 1000).toFixed(6),
      text: params.message,
    };
  } else if (params.canal === 'csv') {
    endpoint = '/api/ingest/csv';
    const d = now;
    const pad = (n: number) => String(n).padStart(2, '0');
    const dataHora = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
    body = {
      id_pedido: params.id_pedido,
      thread_id: params.thread_id,
      solicitante: params.requester.nome,
      email: params.requester.email,
      area: params.requester.area,
      data_hora: dataHora,
      texto: params.message,
    };
  } else {
    endpoint = '/api/ingest/email';
    const rfcDate = now.toUTCString();
    const rawEML = [
      `From: ${params.requester.nome} <${params.requester.email}>`,
      `To: financeiro@empresa.com`,
      `Subject: Solicitacao de comprovante`,
      `Date: ${rfcDate}`,
      `Message-ID: <${params.id_pedido}@sim.local>`,
      `In-Reply-To: <${params.thread_id}@sim.local>`,
      `MIME-Version: 1.0`,
      `Content-Type: text/plain; charset="utf-8"`,
      ``,
      params.message,
    ].join('\r\n');
    body = {
      id_pedido: params.id_pedido,
      thread_id: params.thread_id,
      raw_eml: rawEML,
    };
  }

  const res = await fetch(endpoint, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'application/json',
      'X-Thread-ID': params.thread_id,
    },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    const text = await res.text().catch(() => '');
    throw new Error(`HTTP ${res.status}: ${text || res.statusText}`);
  }
  const decision = (await res.json()) as DecisionOutput;
  return {
    decision,
    thread_id: res.headers.get('X-Thread-ID') || params.thread_id,
    turn_number: Number(res.headers.get('X-Turn-Number') || '1'),
    session_status: res.headers.get('X-Session-Status') || '',
  };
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
