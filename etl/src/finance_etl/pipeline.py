"""End-to-end Fluxo A pipeline: parse, enrich, deduplicate (via=2), bulk COPY to Postgres 19, and report."""

from __future__ import annotations

import datetime as dt
import json
import time
from collections import Counter, defaultdict
from pathlib import Path
from typing import Any

import psycopg

from finance_etl.models import CostCenter, QuarantineRecord, ReceiptRecord, Requester, Supplier
from finance_etl.parsers import parse_excel_file, parse_masters, parse_txt_file, parse_xml_file


def enrich_and_deduplicate(
    records: list[ReceiptRecord],
    cost_centers: dict[str, CostCenter],
    suppliers_by_cnpj: dict[str, Supplier],
    anomaly_counts: Counter[str],
) -> dict[str, int]:
    """Enrich records with master data (Rule 2 fallback + conservative payroll) and mark canonical vias (Rule 3)."""
    suppliers_by_name: dict[str, Supplier] = {
        s.razao_social_normalizada: s for s in suppliers_by_cnpj.values()
    }

    # First pass: link suppliers, recover missing CNPJ / CC, and resolve area_dona + is_folha
    for rec in records:
        supplier: Supplier | None = None
        if rec.cnpj and rec.cnpj in suppliers_by_cnpj:
            supplier = suppliers_by_cnpj[rec.cnpj]
        elif rec.favorecido_normalizado in suppliers_by_name:
            supplier = suppliers_by_name[rec.favorecido_normalizado]
            if rec.cnpj is None:
                rec.cnpj = supplier.cnpj
                rec.anomalias_corrigidas.append("RECOVERED_CNPJ_FROM_MASTER")
                anomaly_counts["RECOVERED_CNPJ_FROM_MASTER"] += 1

        # Normalize favorecido display name to master razao_social when exact CNPJ matches (fixes uppercase/accentless fixed-width TXT!)
        if supplier is not None and rec.origem_formato == "txt":
            rec.favorecido = supplier.razao_social
            rec.favorecido_normalizado = supplier.razao_social_normalizada

        # Validate or infer centro_custo (Rule 2: fallback to supplier's default cost center)
        if rec.centro_custo not in cost_centers:
            if rec.centro_custo is not None:
                rec.anomalias_corrigidas.append("INVALID_CC_REPLACED_BY_SUPPLIER_DEFAULT")
                anomaly_counts["INVALID_CC_REPLACED_BY_SUPPLIER_DEFAULT"] += 1
            if supplier is not None and supplier.centro_custo_padrao in cost_centers:
                rec.centro_custo = supplier.centro_custo_padrao
                rec.centro_custo_inferido = True
                rec.anomalias_corrigidas.append("RECOVERED_CC_FROM_SUPPLIER_DEFAULT")
                anomaly_counts["RECOVERED_CC_FROM_SUPPLIER_DEFAULT"] += 1
            else:
                rec.centro_custo = None
                anomaly_counts["UNRESOLVED_CENTRO_CUSTO"] += 1

        cc_obj = cost_centers.get(rec.centro_custo) if rec.centro_custo else None
        if cc_obj is not None:
            rec.area_dona = cc_obj.area_dona
            rec.is_folha = cc_obj.is_folha
        else:
            rec.area_dona = None
            rec.is_folha = False

        # Conservative payroll rule (PRD Section 7): any payroll indicator marks is_folha = True
        if (
            not rec.is_folha
            and (
                "FOLHA" in rec.favorecido_normalizado
                or "FOLHA" in rec.descricao.upper()
                or "SALARIO" in rec.descricao.upper()
            )
        ):
            rec.is_folha = True
            rec.anomalias_corrigidas.append("CONSERVATIVE_PAYROLL_FLAG")
            anomaly_counts["CONSERVATIVE_PAYROLL_FLAG"] += 1

    # Second pass: canonical deduplication per protocolo (Rule 3: 2ª via supersedes 1ª via)
    by_protocol: dict[str, list[ReceiptRecord]] = defaultdict(list)
    for rec in records:
        by_protocol[rec.protocolo].append(rec)

    duplicate_groups = 0
    second_via_winners = 0

    for proto, group in by_protocol.items():
        if len(group) == 1:
            group[0].is_canonical = True
            continue

        duplicate_groups += 1

        def _rank(r: ReceiptRecord) -> tuple[int, float, int, str]:
            emit_ts = r.emitido_em.timestamp() if r.emitido_em else 0.0
            completeness = (
                (1 if r.data_pagamento is not None else 0)
                + (1 if r.valor_centavos is not None else 0)
                + (1 if r.centro_custo is not None else 0)
                + (1 if r.cnpj is not None else 0)
            )
            return (r.via, emit_ts, completeness, r.arquivo)

        group_sorted = sorted(group, key=_rank, reverse=True)
        winner = group_sorted[0]
        winner.is_canonical = True
        if winner.via >= 2:
            second_via_winners += 1

        # Backfill any missing field on winner from peer copies of the same payment
        for peer in group_sorted[1:]:
            peer.is_canonical = False
            if winner.data_pagamento is None and peer.data_pagamento is not None:
                winner.data_pagamento = peer.data_pagamento
                winner.anomalias_corrigidas.append("BACKFILLED_DATE_FROM_PEER_VIA")
                anomaly_counts["BACKFILLED_DATE_FROM_PEER_VIA"] += 1
            if winner.valor_centavos is None and peer.valor_centavos is not None:
                winner.valor_centavos = peer.valor_centavos
                winner.anomalias_corrigidas.append("BACKFILLED_VALOR_FROM_PEER_VIA")
                anomaly_counts["BACKFILLED_VALOR_FROM_PEER_VIA"] += 1
            if winner.centro_custo is None and peer.centro_custo is not None:
                winner.centro_custo = peer.centro_custo
                winner.area_dona = peer.area_dona
                winner.is_folha = peer.is_folha
                winner.anomalias_corrigidas.append("BACKFILLED_CC_FROM_PEER_VIA")
                anomaly_counts["BACKFILLED_CC_FROM_PEER_VIA"] += 1
            if winner.cnpj is None and peer.cnpj is not None:
                winner.cnpj = peer.cnpj
                winner.anomalias_corrigidas.append("BACKFILLED_CNPJ_FROM_PEER_VIA")
                anomaly_counts["BACKFILLED_CNPJ_FROM_PEER_VIA"] += 1

    return {
        "unique_protocols": len(by_protocol),
        "duplicate_protocol_groups": duplicate_groups,
        "second_via_winners": second_via_winners,
    }


def load_to_postgres(
    database_url: str,
    cost_centers: dict[str, CostCenter],
    suppliers: dict[str, Supplier],
    requesters: list[Requester],
    records: list[ReceiptRecord],
    quarantine: list[QuarantineRecord],
) -> None:
    """Atomically load sanitized master tables, receipts, and quarantine into PostgreSQL 19 via COPY."""
    with psycopg.connect(database_url) as conn:
        with conn.cursor() as cur:
            cur.execute(
                """
                TRUNCATE TABLE
                    consulta.comprovantes,
                    consulta.quarentena_comprovantes,
                    consulta.fornecedores,
                    consulta.solicitantes,
                    consulta.centros_custo
                RESTART IDENTITY CASCADE;
                """
            )

            with cur.copy(
                "COPY consulta.centros_custo (codigo, descricao, area_dona, restrito_raw, is_folha) FROM STDIN"
            ) as copy:
                for cc in cost_centers.values():
                    copy.write_row((cc.codigo, cc.descricao, cc.area_dona, cc.restrito_raw, cc.is_folha))

            with cur.copy(
                "COPY consulta.fornecedores (cnpj, razao_social, razao_social_normalizada, centro_custo_padrao) FROM STDIN"
            ) as copy:
                for s in suppliers.values():
                    copy.write_row((s.cnpj, s.razao_social, s.razao_social_normalizada, s.centro_custo_padrao))

            with cur.copy(
                "COPY consulta.solicitantes (email, nome, area, id_slack) FROM STDIN"
            ) as copy:
                for r in requesters:
                    copy.write_row((r.email, r.nome, r.area, r.id_slack))

            with cur.copy(
                """
                COPY consulta.comprovantes (
                    protocolo, arquivo, origem_formato, data_pagamento, valor_centavos,
                    favorecido, favorecido_normalizado, cnpj, centro_custo, centro_custo_inferido,
                    area_dona, is_folha, forma_pagamento, conta_destino_mascarada, via,
                    emitido_em, descricao, is_canonical, anomalias_corrigidas
                ) FROM STDIN
                """
            ) as copy:
                for rec in records:
                    copy.write_row(
                        (
                            rec.protocolo,
                            rec.arquivo,
                            rec.origem_formato,
                            rec.data_pagamento,
                            rec.valor_centavos,
                            rec.favorecido,
                            rec.favorecido_normalizado,
                            rec.cnpj,
                            rec.centro_custo,
                            rec.centro_custo_inferido,
                            rec.area_dona,
                            rec.is_folha,
                            rec.forma_pagamento,
                            rec.conta_destino_mascarada,
                            rec.via,
                            rec.emitido_em,
                            rec.descricao,
                            rec.is_canonical,
                            rec.anomalias_corrigidas,
                        )
                    )

            with cur.copy(
                """
                COPY consulta.quarentena_comprovantes (
                    arquivo, origem_formato, linha_ou_ref, motivo, protocolo_bruto, snippet_sanitizado
                ) FROM STDIN
                """
            ) as copy:
                for q in quarantine:
                    copy.write_row(
                        (
                            q.arquivo,
                            q.origem_formato,
                            q.linha_ou_ref,
                            q.motivo,
                            q.protocolo_bruto,
                            q.snippet_sanitizado,
                        )
                    )

            cur.execute("ANALYZE consulta.centros_custo;")
            cur.execute("ANALYZE consulta.fornecedores;")
            cur.execute("ANALYZE consulta.solicitantes;")
            cur.execute("ANALYZE consulta.comprovantes;")
        conn.commit()


def write_quality_report(report: dict[str, Any], report_dir: Path) -> tuple[Path, Path]:
    """Generate machine-readable JSON and human-readable Markdown Data Quality Reports."""
    report_dir.mkdir(parents=True, exist_ok=True)
    json_path = report_dir / "data_quality_report.json"
    md_path = report_dir / "data_quality_report.md"

    json_path.write_text(json.dumps(report, indent=2, ensure_ascii=False), encoding="utf-8")

    lines = [
        "# Relatório de Qualidade de Dados — Fluxo A (ETL)",
        "",
        f"- **Gerado em:** {report['generated_at']}",
        f"- **Tempo total de processamento:** {report['duration_seconds']:.2f}s",
        "",
        "## 1. Resumo Quantitativo",
        "",
        "| Métrica | Quantidade |",
        "| :--- | ---: |",
        f"| Arquivos XML processados | {report['files']['xml']} |",
        f"| Arquivos TXT processados | {report['files']['txt']} |",
        f"| Arquivos Excel processados | {report['files']['excel']} |",
        f"| Registros válidos carregados (total) | {report['records']['valid_total']} |",
        f"| Protocolos únicos (registros canônicos) | {report['records']['unique_protocols']} |",
        f"| Grupos com duplicidade / múltiplas vias | {report['records']['duplicate_protocol_groups']} |",
        f"| Pagamentos resolvidos para 2ª via | {report['records']['second_via_winners']} |",
        f"| Registros colocados em quarentena | {report['records']['quarantined_total']} |",
        f"| Comprovantes classificados como Folha (`CC-RH-02`) | {report['records']['payroll_canonical']} |",
        "",
        "## 2. Anomalias Detectadas e Tratamentos Aplicados",
        "",
        "| Tipo de Anomalia / Tratamento | Ocorrências |",
        "| :--- | ---: |",
    ]
    for k, v in sorted(report["anomalies"].items(), key=lambda kv: (-kv[1], kv[0])):
        lines.append(f"| `{k}` | {v} |")

    lines.extend(
        [
            "",
            "## 3. Motivos de Quarentena",
            "",
            "| Motivo | Registros |",
            "| :--- | ---: |",
        ]
    )
    for k, v in sorted(report["quarantine_by_reason"].items(), key=lambda kv: (-kv[1], kv[0])):
        lines.append(f"| `{k}` | {v} |")

    md_path.write_text("\n".join(lines) + "\n", encoding="utf-8")
    return md_path, json_path


def resolve_data_dir(data_dir: Path) -> Path:
    """Resolve dataset root whether files sit directly in input/ or inside an extracted subfolder (e.g., input/base_candidato/)."""
    if (data_dir / "centros_de_custo.xlsx").exists():
        return data_dir
    if data_dir.is_dir():
        for child in sorted(data_dir.iterdir()):
            if child.is_dir() and (child / "centros_de_custo.xlsx").exists():
                return child
    return data_dir


def run_etl(data_dir: Path, database_url: str | None, report_dir: Path) -> dict[str, Any]:
    """Execute full Fluxo A ETL over data_dir, load into Postgres (if URL given), and emit quality report."""
    started = time.perf_counter()
    anomaly_counts: Counter[str] = Counter()
    resolved_dir = resolve_data_dir(data_dir)

    cost_centers, suppliers, requesters = parse_masters(resolved_dir / "centros_de_custo.xlsx")

    comp_dir = resolved_dir / "comprovantes"
    xml_files = sorted((comp_dir / "xml").glob("*.xml"))
    txt_files = sorted((comp_dir / "txt").glob("*.txt"))
    xlsx_files = sorted((comp_dir / "excel").glob("*.xlsx"))

    all_records: list[ReceiptRecord] = []
    all_quarantine: list[QuarantineRecord] = []

    for p in xml_files:
        recs, quar = parse_xml_file(p, anomaly_counts)
        all_records.extend(recs)
        all_quarantine.extend(quar)

    for p in txt_files:
        recs, quar = parse_txt_file(p, anomaly_counts)
        all_records.extend(recs)
        all_quarantine.extend(quar)

    for p in xlsx_files:
        recs, quar = parse_excel_file(p, anomaly_counts)
        all_records.extend(recs)
        all_quarantine.extend(quar)

    dedup_stats = enrich_and_deduplicate(all_records, cost_centers, suppliers, anomaly_counts)

    if database_url:
        load_to_postgres(database_url, cost_centers, suppliers, requesters, all_records, all_quarantine)

    elapsed = time.perf_counter() - started
    quarantine_by_reason = Counter(q.motivo for q in all_quarantine)
    payroll_canonical = sum(1 for r in all_records if r.is_canonical and r.is_folha)
    by_format = Counter(r.origem_formato for r in all_records)

    report = {
        "generated_at": dt.datetime.now(dt.timezone.utc).isoformat(),
        "duration_seconds": round(elapsed, 3),
        "files": {
            "xml": len(xml_files),
            "txt": len(txt_files),
            "excel": len(xlsx_files),
        },
        "masters": {
            "centros_custo": len(cost_centers),
            "fornecedores": len(suppliers),
            "solicitantes": len(requesters),
        },
        "records": {
            "valid_total": len(all_records),
            "by_format": dict(by_format),
            "unique_protocols": dedup_stats["unique_protocols"],
            "duplicate_protocol_groups": dedup_stats["duplicate_protocol_groups"],
            "second_via_winners": dedup_stats["second_via_winners"],
            "quarantined_total": len(all_quarantine),
            "payroll_canonical": payroll_canonical,
        },
        "anomalies": dict(anomaly_counts),
        "quarantine_by_reason": dict(quarantine_by_reason),
    }

    write_quality_report(report, report_dir)
    return report
