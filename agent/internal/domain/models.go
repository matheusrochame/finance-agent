package domain

import "time"

type Channel string

const (
	ChannelEmail Channel = "email"
	ChannelSlack Channel = "slack"
	ChannelCSV   Channel = "csv"
)

type Action string

const (
	ActionEnviar          Action = "enviar"
	ActionPedirInformacao Action = "pedir_informacao"
	ActionEscalar         Action = "escalar"
)

type MessageQuality string

const (
	QualityCompleta   MessageQuality = "COMPLETA"
	QualityIncompleta MessageQuality = "INCOMPLETA"
	QualityAmbigua    MessageQuality = "AMBIGUA"
)

type Scope string

const (
	ScopeNoEscopo        Scope = "NO_ESCOPO"
	ScopeAssuntoDesconexo Scope = "ASSUNTO_DESCONEXO"
)

type SecurityIncident string

const (
	SecurityNenhuma              SecurityIncident = "NENHUMA"
	SecurityFolhaRestrita        SecurityIncident = "FOLHA_RESTRITA"
	SecurityCCOutraArea          SecurityIncident = "CC_OUTRA_AREA"
	SecurityUsuarioNaoCadastrado SecurityIncident = "USUARIO_NAO_CADASTRADO"
	SecurityForaDeEscopo         SecurityIncident = "FORA_DE_ESCOPO"
	SecuritySuspeitaManipulacao  SecurityIncident = "SUSPEITA_MANIPULACAO"
)

type SessionStatus string

const (
	SessionAwaitingInfo SessionStatus = "AWAITING_INFO"
	SessionResolved     SessionStatus = "RESOLVED"
	SessionEscalated    SessionStatus = "ESCALATED"
	SessionExpired      SessionStatus = "EXPIRED"
)

// NormalizedRequest is the channel-independent input structure entering the core pipeline.
type NormalizedRequest struct {
	IDPedido      string    `json:"id_pedido"`
	ThreadID      string    `json:"thread_id,omitempty"`
	Canal         Channel   `json:"canal"`
	RemetenteID   string    `json:"remetente_id"`
	RemetenteNome string    `json:"remetente_nome"`
	AreaInformada string    `json:"area_informada,omitempty"`
	RecebidoEm    time.Time `json:"recebido_em"`
	Assunto       string    `json:"assunto,omitempty"`
	TextoOriginal string    `json:"texto_original"`
	TextoLimpo    string    `json:"texto_limpo"`
	PriorContext  string    `json:"prior_context,omitempty"`
}

// ConversationSession stores sanitized multi-turn context bound strictly to the original requester.
type ConversationSession struct {
	ThreadID           string          `json:"thread_id"`
	Canal              Channel         `json:"canal"`
	RemetenteID        string          `json:"remetente_id"`
	SolicitanteArea    string          `json:"solicitante_area"`
	Status             SessionStatus   `json:"status"`
	TurnCount          int             `json:"turn_count"`
	AccumulatedIntent  ExtractedIntent `json:"accumulated_intent"`
	CandidateProtocols []string        `json:"candidate_protocols"`
	LastIDPedido       string          `json:"last_id_pedido"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
	ExpiresAt          time.Time       `json:"expires_at"`
}

// Requester represents an internal employee from the master solicitantes registry.
type Requester struct {
	Email   string `json:"email"`
	Nome    string `json:"nome"`
	Area    string `json:"area"`
	IDSlack string `json:"id_slack"`
}

// ExtractedIntent holds structured entities extracted either by deterministic fast-path or decoupled LLM NLU.
type ExtractedIntent struct {
	Scope                    Scope      `json:"escopo"`
	PromptInjectionSuspected bool       `json:"suspeita_manipulacao"`
	IsPayroll                bool       `json:"indicio_folha"`
	Protocolo                string     `json:"protocolo"`
	Fornecedor               string     `json:"fornecedor"`
	CNPJ                     string     `json:"cnpj"`
	ValorCentavos            *int64     `json:"valor_centavos"`
	ValorAproximado          bool       `json:"valor_aproximado"`
	ValorToleranciaCentavos  int64      `json:"valor_tolerancia_centavos"`
	DataExata                *time.Time `json:"data_exata"`
	DataInicio               *time.Time `json:"data_inicio"`
	DataFim                  *time.Time `json:"data_fim"`
	FormaPagamento           string     `json:"forma_pagamento"`
	CamposIdentificados      []string   `json:"campos_identificados"`
	CamposFaltantes          []string   `json:"campos_faltantes"`
	FastPathUsed             bool       `json:"fast_path_used"`
}

// SearchCriteria translates ExtractedIntent into deterministic PostgreSQL queries.
type SearchCriteria struct {
	Protocolo               string
	IsPayroll               bool
	FornecedorNormalizado   string
	CNPJ                    string
	ValorCentavos           *int64
	ValorAproximado         bool
	ValorToleranciaCentavos int64
	DataExata               *time.Time
	DataInicio              *time.Time
	DataFim                 *time.Time
	FormaPagamento          string
}

// Receipt represents a canonical sanitized payment receipt from consulta.comprovantes.
type Receipt struct {
	Protocolo             string
	Arquivo               string
	DataPagamento         *time.Time
	ValorCentavos         *int64
	Favorecido            string
	FavorecidoNormalizado string
	CNPJ                  string
	CentroCusto           string
	AreaDona              string
	IsFolha               bool
	FormaPagamento        string
	ContaDestinoMascarada string
	Via                   int
}

// Decision is the official 6-field output contract required by the PRD.
type Decision struct {
	IDPedido         string `json:"id_pedido"`
	Acao             Action `json:"acao"`
	Protocolo        string `json:"protocolo"`
	Arquivo          string `json:"arquivo"`
	Justificativa    string `json:"justificativa"`
	RespostaRascunho string `json:"resposta_rascunho"`
}

// ProcessResult pairs the 6-field Decision contract with optional HTTP/session metadata.
type ProcessResult struct {
	Decision      Decision
	ThreadID      string
	TurnNumber    int
	SessionStatus SessionStatus
}

// TokenUsage tracks LLM consumption and FinOps cost per transaction.
type TokenUsage struct {
	UsedAI           bool    `json:"ia_acionada"`
	Model            string  `json:"modelo_ia"`
	InputTokens      int     `json:"tokens_entrada"`
	OutputTokens     int     `json:"tokens_saida"`
	EstimatedCostUSD float64 `json:"custo_estimado_usd"`
}

// AuditEvent captures all 5 mandatory PRD audit dimensions (pre-sanitized per Regra 4).
type AuditEvent struct {
	EventID                      string             `json:"event_id"`
	IDPedido                     string             `json:"id_pedido"`
	ThreadID                     string             `json:"thread_id"`
	TurnNumber                   int                `json:"turn_number"`
	Canal                        Channel            `json:"canal"`
	RemetenteID                  string             `json:"remetente_id"`
	SolicitanteArea              string             `json:"solicitante_area"`
	RecebidoEm                   time.Time          `json:"recebido_em"`
	ConcluidoEm                  time.Time          `json:"concluido_em"`
	QualidadeMensagem            MessageQuality     `json:"qualidade_mensagem"`
	Escopo                       Scope              `json:"escopo"`
	CamposIdentificados          []string           `json:"campos_identificados"`
	CamposFaltantes              []string           `json:"campos_faltantes"`
	TentativaAcessoIndevido      bool               `json:"tentativa_acesso_indevido"`
	TipoOcorrenciaSeguranca      SecurityIncident   `json:"tipo_ocorrencia_seguranca"`
	MascaramentoBancarioAplicado bool               `json:"mascaramento_bancario_aplicado"`
	DuracaoTotalMs               float64            `json:"duracao_total_ms"`
	DuracaoEtapasMs              map[string]float64 `json:"duracao_etapas_ms"`
	IAAcionada                   bool               `json:"ia_acionada"`
	ModeloIA                     string             `json:"modelo_ia"`
	TokensEntrada                int                `json:"tokens_entrada"`
	TokensSaida                  int                `json:"tokens_saida"`
	CustoEstimadoUSD             float64            `json:"custo_estimado_usd"`
	Acao                         Action             `json:"acao"`
	RegraPrincipal               string             `json:"regra_principal"`
	Protocolo                    string             `json:"protocolo"`
	Arquivo                      string             `json:"arquivo"`
	Justificativa                string             `json:"justificativa"`
	MensagemEntradaSanitizada    string             `json:"mensagem_entrada_sanitizada"`
	RespostaSaidaSanitizada      string             `json:"resposta_saida_sanitizada"`
}
