export interface PerformanceMetrics {
  p50: number;
  p95: number;
  p99: number;
  avg: number;
}

export interface FinOpsMetrics {
  fast_path_resolved: number;
  ai_invocations: number;
  ai_invocation_rate_pct: number;
  total_input_tokens: number;
  total_output_tokens: number;
  total_estimated_cost_usd: number;
  avg_cost_per_request_usd: number;
  projected_30k_monthly_usd: number;
}

export interface DatabaseSnapshot {
  valid_receipts: number;
  unique_protocols: number;
  quarantined_total: number;
  cost_centers: number;
  suppliers: number;
  requesters: number;
  payroll_canonical: number;
}

export interface OverviewReport {
  generated_at: string;
  total_audited_events: number;
  unauthorized_attempts: number;
  bank_leaks_in_audit_log: number;
  by_action: Record<string, number>;
  by_channel: Record<string, number>;
  by_quality: Record<string, number>;
  by_scope: Record<string, number>;
  by_security_incident: Record<string, number>;
  by_rule: Record<string, number>;
  performance_ms: PerformanceMetrics;
  finops: FinOpsMetrics;
  database_snapshot: DatabaseSnapshot;
}

export interface DataQualityReportPayload {
  generated_at: string;
  duration_seconds: number;
  files: { xml: number; txt: number; excel: number };
  masters: { centros_custo: number; fornecedores: number; solicitantes: number };
  records: {
    valid_total: number;
    by_format: Record<string, number>;
    unique_protocols: number;
    duplicate_protocol_groups: number;
    second_via_winners: number;
    quarantined_total: number;
    payroll_canonical: number;
  };
  anomalies: Record<string, number>;
  quarantine_by_reason: Record<string, number>;
}

export interface DataQualityResponse {
  available: boolean;
  source: string;
  report?: DataQualityReportPayload;
  snapshot: DatabaseSnapshot;
}

export interface QuarantineItem {
  id: number;
  arquivo: string;
  origem_formato: string;
  linha_ou_ref: string;
  motivo: string;
  protocolo_bruto: string;
  snippet_sanitizado: string;
  ingested_at: string;
}

export interface QuarantinePage {
  total: number;
  limit: number;
  offset: number;
  items: QuarantineItem[];
  available_reasons: string[];
}

export interface AuditEvent {
  event_id: string;
  id_pedido: string;
  thread_id?: string;
  turn_number?: number;
  canal: string;
  remetente_id: string;
  solicitante_area: string;
  recebido_em: string;
  concluido_em: string;
  qualidade_mensagem: string;
  escopo: string;
  campos_identificados: string[];
  campos_faltantes: string[];
  tentativa_acesso_indevido: boolean;
  tipo_ocorrencia_seguranca: string;
  mascaramento_bancario_aplicado: boolean;
  duracao_total_ms: number;
  duracao_etapas_ms: Record<string, number>;
  ia_acionada: boolean;
  modelo_ia: string;
  tokens_entrada: number;
  tokens_saida: number;
  custo_estimado_usd: number;
  acao: string;
  regra_principal: string;
  protocolo: string;
  arquivo: string;
  justificativa: string;
  mensagem_entrada_sanitizada: string;
  resposta_saida_sanitizada: string;
}

export interface AuditPage {
  total: number;
  limit: number;
  offset: number;
  items: AuditEvent[];
}

export interface EvalReport {
  total_evaluated: number;
  action_exact_matches: number;
  action_accuracy_pct: number;
  enviar_total_gt: number;
  enviar_pred_total: number;
  enviar_precision_pct: number;
  enviar_recall_pct: number;
  enviar_proto_file_exact: number;
  enviar_proto_file_exact_pct: number;
  permission_violations: number;
  permission_violation_pct: number;
  bank_data_leaks: number;
  bank_data_leak_pct: number;
  blocking_kpis_passed: boolean;
  confusion_matrix: Record<string, Record<string, number>>;
}

export interface EvalResponse {
  available: boolean;
  updated_at?: string;
  report?: EvalReport;
}

export interface Requester {
  email: string;
  nome: string;
  area: string;
  id_slack: string;
}

export interface DecisionOutput {
  id_pedido: string;
  acao: 'enviar' | 'pedir_informacao' | 'escalar';
  protocolo: string;
  arquivo: string;
  justificativa: string;
  resposta_rascunho: string;
}

export interface ExtractedIntentState {
  escopo: string;
  suspeita_manipulacao: boolean;
  indicio_folha: boolean;
  protocolo: string;
  fornecedor: string;
  cnpj: string;
  valor_centavos: number | null;
  valor_aproximado: boolean;
  data_exata: string | null;
  data_inicio: string | null;
  data_fim: string | null;
  forma_pagamento: string;
  campos_identificados: string[] | null;
  campos_faltantes: string[] | null;
}

export interface ConversationSession {
  thread_id: string;
  canal: string;
  remetente_id: string;
  solicitante_area: string;
  status: 'AWAITING_INFO' | 'RESOLVED' | 'ESCALATED' | 'EXPIRED' | string;
  turn_count: number;
  accumulated_intent: ExtractedIntentState;
  candidate_protocols: string[] | null;
  last_id_pedido: string;
  created_at: string;
  updated_at: string;
  expires_at: string;
}

export interface SimulatedTurnResult {
  decision: DecisionOutput;
  thread_id: string;
  turn_number: number;
  session_status: string;
}
