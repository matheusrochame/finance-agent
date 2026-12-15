"""Domain dataclasses for Fluxo A (ETL & Data Quality)."""

from __future__ import annotations

import datetime as dt
from dataclasses import dataclass, field


@dataclass(slots=True)
class CostCenter:
    codigo: str
    descricao: str
    area_dona: str
    restrito_raw: str
    is_folha: bool


@dataclass(slots=True)
class Supplier:
    cnpj: str
    razao_social: str
    razao_social_normalizada: str
    centro_custo_padrao: str | None


@dataclass(slots=True)
class Requester:
    email: str
    nome: str
    area: str
    id_slack: str


@dataclass(slots=True)
class ReceiptRecord:
    protocolo: str
    arquivo: str
    origem_formato: str
    data_pagamento: dt.date | None
    valor_centavos: int | None
    favorecido: str
    favorecido_normalizado: str
    cnpj: str | None
    centro_custo: str | None
    centro_custo_inferido: bool = False
    area_dona: str | None = None
    is_folha: bool = False
    forma_pagamento: str = ""
    conta_destino_mascarada: str = ""
    via: int = 1
    emitido_em: dt.datetime | None = None
    descricao: str = ""
    is_canonical: bool = True
    anomalias_corrigidas: list[str] = field(default_factory=list)


@dataclass(slots=True)
class QuarantineRecord:
    arquivo: str
    origem_formato: str
    linha_ou_ref: str
    motivo: str
    protocolo_bruto: str = ""
    snippet_sanitizado: str = ""
