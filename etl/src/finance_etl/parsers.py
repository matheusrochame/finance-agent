"""Resilient parsers for master tables and legacy XML, TXT, and Excel receipts."""

from __future__ import annotations

import re
from collections import Counter
from pathlib import Path
from typing import Any

import openpyxl
from lxml import etree

from finance_etl.cleaners import (
    clean_display_text,
    mask_bank_account,
    normalize_cnpj,
    normalize_forma,
    normalize_protocol,
    normalize_text,
    parse_date,
    parse_emitido_em,
    parse_money_cents,
    parse_via,
)
from finance_etl.models import CostCenter, QuarantineRecord, ReceiptRecord, Requester, Supplier

AMP_RE = re.compile(r"&(?!amp;|lt;|gt;|quot;|apos;|#\d+;|#x[0-9a-fA-F]+;)")
UNCLOSED_TAG_RE = re.compile(r"<(CC|tipo)>([^<]+)<(?!/(?:\1)>)")
STANDALONE_DATE_RE = re.compile(r"^(?:\d{4}-\d{2}-\d{2}|\d{1,2}/\d{1,2}/\d{2,4}|\d{1,2}-[a-zA-ZçÇ]{3,9}-\d{2,4})$")
SEMI_DATE_VAL_RE = re.compile(r"^(\d{1,2}[-/][a-zA-Z0-9çÇ]{2,9}[-/]20\d{2}|20\d{2}-\d{2}-\d{2})(R\$\s*[\d.,]+|\d[\d.]*,\d{2}|\d+\.\d{2})$")
SEMI_VAL_FAV_RE = re.compile(r"^(R\$\s*[\d.,]+|\d[\d.]*,\d{2}|\d+\.\d{2})([A-Za-zÀ-ÿ].+)$")
SEMI_FAV_CNPJ_RE = re.compile(r"^(.+?)(\d{2}\.\d{3}\.\d{3}/\d{4}-\d{2}|\d{14})$")
SENSITIVE_SNIPPET_RE = re.compile(r"(BOL:\d{20,}|\d{3}/\d{4}/\d{4,}-\d|\b\d{44,48}\b)")

EXCEL_HEADER_TOKENS = {
    "id",
    "protocolo",
    "dt. pagamento",
    "data",
    "data_pgto",
    "fornecedor",
    "favorecido",
    "razao_social",
}


def _sanitize_snippet(text: str, limit: int = 160) -> str:
    masked = SENSITIVE_SNIPPET_RE.sub("[DADO_BANCARIO_OMITIDO]", text)
    return " ".join(masked.split())[:limit]


def parse_masters(xlsx_path: Path) -> tuple[dict[str, CostCenter], dict[str, Supplier], list[Requester]]:
    """Parse centros_de_custo.xlsx (sheets: centros_de_custo, fornecedores, solicitantes)."""
    wb = openpyxl.load_workbook(xlsx_path, read_only=True, data_only=True)
    try:
        cost_centers: dict[str, CostCenter] = {}
        for idx, row in enumerate(wb["centros_de_custo"].iter_rows(values_only=True)):
            if idx == 0 or not row or not row[0]:
                continue
            codigo = str(row[0]).strip().upper()
            descricao = clean_display_text(str(row[1] or ""))
            area_dona = clean_display_text(str(row[2] or ""))
            restrito_raw = clean_display_text(str(row[3] or "não"))
            is_folha = (
                codigo == "CC-RH-02"
                or "folha" in descricao.lower()
                or restrito_raw.lower().startswith("sim")
            )
            cost_centers[codigo] = CostCenter(
                codigo=codigo,
                descricao=descricao,
                area_dona=area_dona,
                restrito_raw=restrito_raw,
                is_folha=is_folha,
            )

        suppliers: dict[str, Supplier] = {}
        for idx, row in enumerate(wb["fornecedores"].iter_rows(values_only=True)):
            if idx == 0 or not row or not row[0]:
                continue
            razao = clean_display_text(str(row[0]))
            cnpj, _ = normalize_cnpj(row[1])
            cc_default = str(row[2]).strip().upper() if row[2] else None
            if cnpj:
                suppliers[cnpj] = Supplier(
                    cnpj=cnpj,
                    razao_social=razao,
                    razao_social_normalizada=normalize_text(razao),
                    centro_custo_padrao=cc_default,
                )

        requesters: list[Requester] = []
        for idx, row in enumerate(wb["solicitantes"].iter_rows(values_only=True)):
            if idx == 0 or not row or not row[1]:
                continue
            requesters.append(
                Requester(
                    nome=clean_display_text(str(row[0] or "")),
                    email=str(row[1]).strip().lower(),
                    area=clean_display_text(str(row[2] or "")),
                    id_slack=str(row[3]).strip(),
                )
            )
        return cost_centers, suppliers, requesters
    finally:
        wb.close()


def parse_xml_file(
    path: Path,
    anomaly_counts: Counter[str],
) -> tuple[list[ReceiptRecord], list[QuarantineRecord]]:
    """Parse XML v1 (<pagamento>) and v2 (<Registro>), recovering malformed XMLs safely."""
    records: list[ReceiptRecord] = []
    quarantine: list[QuarantineRecord] = []
    arquivo = path.name

    raw = path.read_bytes()
    try:
        text = raw.decode("utf-8")
    except UnicodeDecodeError:
        text = raw.decode("cp1252", errors="replace")
        anomaly_counts["XML_NON_UTF8_ENCODING"] += 1

    file_anomalies: list[str] = []
    fixed = AMP_RE.sub("&amp;", text)
    if fixed != text:
        anomaly_counts["XML_REPAIRED_UNESCAPED_AMP"] += 1
        file_anomalies.append("XML_REPAIRED_UNESCAPED_AMP")

    fixed2 = UNCLOSED_TAG_RE.sub(r"<\1>\2</\1><", fixed)
    if fixed2 != fixed:
        anomaly_counts["XML_REPAIRED_UNCLOSED_TAG"] += 1
        file_anomalies.append("XML_REPAIRED_UNCLOSED_TAG")

    # Detect strict parse failure for quality tracking, then recover valid nodes.
    strict_failed = False
    try:
        root = etree.fromstring(fixed2.encode("utf-8"))
    except etree.XMLSyntaxError:
        strict_failed = True
        anomaly_counts["XML_RECOVERED_SYNTAX_ERROR"] += 1
        parser = etree.XMLParser(recover=True, huge_tree=True)
        root = etree.fromstring(fixed2.encode("utf-8"), parser=parser)

    if root is None:
        quarantine.append(
            QuarantineRecord(
                arquivo=arquivo,
                origem_formato="xml",
                linha_ou_ref="file",
                motivo="XML_UNPARSEABLE_ROOT",
                snippet_sanitizado=_sanitize_snippet(text[:200]),
            )
        )
        return records, quarantine

    # Iterate recursively over pagamento and Registro so unclosed </pagamento> nesting never drops records.
    idx = 0
    for el in root.iter("pagamento", "Registro"):
        idx += 1
        rec_anomalies: list[str] = []
        if strict_failed:
            rec_anomalies.append("FROM_RECOVERED_XML_FILE")

        if el.tag == "pagamento":
            # Guard against nested <pagamento> inside parent: only read direct children of el.
            proto_raw = el.findtext("protocolo")
            dt_raw = el.findtext("dataPagamento")
            val_raw = el.findtext("valor")
            forma_raw = el.findtext("tipo")
            fav_el = el.find("favorecido")
            fav_raw = fav_el.findtext("nome") if fav_el is not None else None
            cnpj_raw = fav_el.findtext("cnpj") if fav_el is not None else None
            cc_raw = el.findtext("centroCusto")
            desc_raw = el.findtext("descricao") or ""
            sv_el = el.find("segundaVia")
            via = parse_via(None, is_segunda_via_tag=sv_el is not None)
            emitido_em = parse_emitido_em(sv_el.attrib.get("emitido") if sv_el is not None else None)
            if emitido_em is None and sv_el is not None and sv_el.text:
                emitido_em = parse_emitido_em(sv_el.text)
            conta_el = el.find("contaDestino")
            cod_barras = el.findtext("codigoBarras")
            if cod_barras:
                conta_masked = mask_bank_account(cod_barras, is_boleto=True)
            elif conta_el is not None:
                conta_str = f"{conta_el.attrib.get('banco', '')}/{conta_el.attrib.get('agencia', '')}/{conta_el.attrib.get('conta', '')}"
                conta_masked = mask_bank_account(conta_str, is_boleto=False)
            else:
                conta_masked = ""
        else:
            proto_raw = el.attrib.get("protocolo")
            dt_raw = el.attrib.get("data")
            val_raw = el.attrib.get("vlr")
            forma_raw = el.attrib.get("forma")
            via = parse_via(el.attrib.get("via"))
            emitido_em = parse_emitido_em(el.attrib.get("emitido"))
            fav_el = el.find("Fav")
            fav_raw = fav_el.text if fav_el is not None else None
            cnpj_raw = fav_el.attrib.get("cnpj") if fav_el is not None else None
            cc_raw = el.findtext("CC")
            desc_raw = el.findtext("Obs") or ""
            conta_el = el.find("Conta")
            cod_barras = el.findtext("CodBarras")
            if cod_barras:
                conta_masked = mask_bank_account(cod_barras, is_boleto=True)
            elif conta_el is not None:
                conta_str = f"{conta_el.attrib.get('b', '')}/{conta_el.attrib.get('a', '')}/{conta_el.attrib.get('c', '')}"
                conta_masked = mask_bank_account(conta_str, is_boleto=False)
            else:
                conta_masked = ""

        record, q_rec = _build_record(
            arquivo=arquivo,
            origem_formato="xml",
            ref=f"{el.tag}#{idx}",
            proto_raw=proto_raw,
            dt_raw=dt_raw,
            val_raw=val_raw,
            fav_raw=fav_raw,
            cnpj_raw=cnpj_raw,
            cc_raw=cc_raw,
            forma_raw=forma_raw,
            conta_masked=conta_masked,
            via=via,
            emitido_em=emitido_em,
            descricao=clean_display_text(desc_raw),
            extra_anomalies=rec_anomalies,
            anomaly_counts=anomaly_counts,
            raw_snippet=etree.tostring(el, encoding="unicode")[:200],
        )
        if record is not None:
            records.append(record)
        elif q_rec is not None:
            quarantine.append(q_rec)

    return records, quarantine


def _recover_semicolon_parts(parts: list[str]) -> tuple[list[str] | None, str | None]:
    """Attempt safe recovery when a single ';' delimiter was dropped between adjacent fields."""
    if len(parts) != 8:
        return None, None
    # Expected 9 cols: protocolo;data;valor;favorecido;cnpj;centro_custo;forma;conta_destino;via
    # Case 1: parts[1] has date + valor glued (e.g. '10-jun-2026R$ 3.983,05')
    if not STANDALONE_DATE_RE.match(parts[1].strip()):
        if m := SEMI_DATE_VAL_RE.match(parts[1].strip()):
            return [parts[0], m.group(1), m.group(2), *parts[2:]], "TXT_RECOVERED_MISSING_SEMI_DATE_VAL"
    # Case 2: parts[2] has valor + favorecido glued (e.g. 'R$ 4.101,12Cobalto Materiais S.A.')
    if m := SEMI_VAL_FAV_RE.match(parts[2].strip()):
        return [parts[0], parts[1], m.group(1), m.group(2), *parts[3:]], "TXT_RECOVERED_MISSING_SEMI_VAL_FAV"
    # Case 3: parts[3] has favorecido + cnpj glued (e.g. 'Granito Comércio S.A.99.300.246/0001-00')
    if m := SEMI_FAV_CNPJ_RE.match(parts[3].strip()):
        return [parts[0], parts[1], parts[2], m.group(1), m.group(2), *parts[4:]], "TXT_RECOVERED_MISSING_SEMI_FAV_CNPJ"
    return None, None


def _recover_pipe_parts(parts: list[str]) -> tuple[list[str] | None, str | None]:
    """Attempt safe recovery when an extra empty '|' was injected after date (pipe_cols == 10)."""
    # Expected 9 cols: data|favorecido|cnpj|valor|forma|centro_custo|protocolo|via|conta_destino
    if len(parts) == 10 and parts[1] == "" and parts[2] != "":
        return [parts[0], *parts[2:]], "TXT_RECOVERED_EXTRA_PIPE_DELIMITER"
    return None, None


def parse_txt_file(
    path: Path,
    anomaly_counts: Counter[str],
) -> tuple[list[ReceiptRecord], list[QuarantineRecord]]:
    """Parse TXT files in semicolon, pipe, or fixed-width (103 chars) layouts."""
    records: list[ReceiptRecord] = []
    quarantine: list[QuarantineRecord] = []
    arquivo = path.name

    raw = path.read_bytes()
    file_anomalies: list[str] = []
    try:
        text = raw.decode("utf-8")
    except UnicodeDecodeError:
        text = raw.decode("cp1252", errors="replace")
        anomaly_counts["TXT_NON_UTF8_ENCODING"] += 1
        file_anomalies.append("TXT_NON_UTF8_ENCODING")

    lines = [line for line in text.splitlines() if line.strip()]
    if not lines:
        return records, quarantine

    first = lines[0]
    if ";" in first:
        layout = "semicolon"
    elif "|" in first:
        layout = "pipe"
    else:
        layout = "fixed"

    start_idx = 1 if (layout == "semicolon" and first.lower().startswith("protocolo;")) else 0

    for line_no, line in enumerate(lines[start_idx:], start=start_idx + 1):
        upper_head = line.strip().upper()
        if upper_head.startswith("TOTAL|") or upper_head.startswith("TOTAL;"):
            anomaly_counts["TXT_IGNORED_FOOTER_ROW"] += 1
            continue

        rec_anomalies = list(file_anomalies)

        if layout == "semicolon":
            parts = line.split(";")
            if len(parts) != 9:
                recovered, tag = _recover_semicolon_parts(parts)
                if recovered is not None and tag is not None:
                    parts = recovered
                    rec_anomalies.append(tag)
                    anomaly_counts[tag] += 1
                else:
                    anomaly_counts["TXT_QUARANTINED_BAD_COLUMNS"] += 1
                    quarantine.append(
                        QuarantineRecord(
                            arquivo=arquivo,
                            origem_formato="txt",
                            linha_ou_ref=f"line:{line_no}",
                            motivo=f"SEMICOLON_COLS_{len(parts)}",
                            snippet_sanitizado=_sanitize_snippet(line),
                        )
                    )
                    continue
            proto_raw, dt_raw, val_raw, fav_raw, cnpj_raw, cc_raw, forma_raw, conta_raw, via_raw = parts
            is_fixed_cents = False
        elif layout == "pipe":
            parts = line.split("|")
            if len(parts) != 9:
                recovered, tag = _recover_pipe_parts(parts)
                if recovered is not None and tag is not None:
                    parts = recovered
                    rec_anomalies.append(tag)
                    anomaly_counts[tag] += 1
                else:
                    anomaly_counts["TXT_QUARANTINED_BAD_COLUMNS"] += 1
                    quarantine.append(
                        QuarantineRecord(
                            arquivo=arquivo,
                            origem_formato="txt",
                            linha_ou_ref=f"line:{line_no}",
                            motivo=f"PIPE_COLS_{len(parts)}",
                            snippet_sanitizado=_sanitize_snippet(line),
                        )
                    )
                    continue
            dt_raw, fav_raw, cnpj_raw, val_raw, forma_raw, cc_raw, proto_raw, via_raw, conta_raw = parts
            is_fixed_cents = False
        else:
            # Fixed width (103 chars):
            # [0:8] date YYYYMMDD, [8:21] valor cents (13), [21:35] cnpj (14),
            # [35:75] favorecido (40), [75:85] cc (10), [85:99] protocol (14),
            # [99:102] forma (3), [102:103] via (1)
            if len(line) < 103:
                anomaly_counts["TXT_QUARANTINED_TRUNCATED_FIXED"] += 1
                quarantine.append(
                    QuarantineRecord(
                        arquivo=arquivo,
                        origem_formato="txt",
                        linha_ou_ref=f"line:{line_no}",
                        motivo=f"FIXED_TRUNCATED_LEN_{len(line)}",
                        snippet_sanitizado=_sanitize_snippet(line),
                    )
                )
                continue
            dt_raw = line[0:8]
            val_raw = line[8:21]
            cnpj_raw = line[21:35]
            fav_raw = line[35:75]
            cc_raw = line[75:85]
            proto_raw = line[85:99]
            forma_raw = line[99:102]
            via_raw = line[102:103]
            conta_raw = ""
            is_fixed_cents = True

        forma_norm = normalize_forma(forma_raw)
        conta_masked = mask_bank_account(conta_raw, is_boleto=(forma_norm == "BOL"))

        record, q_rec = _build_record(
            arquivo=arquivo,
            origem_formato="txt",
            ref=f"line:{line_no}",
            proto_raw=proto_raw,
            dt_raw=dt_raw,
            val_raw=val_raw,
            fav_raw=fav_raw,
            cnpj_raw=cnpj_raw,
            cc_raw=cc_raw,
            forma_raw=forma_raw,
            conta_masked=conta_masked,
            via=parse_via(via_raw),
            emitido_em=None,
            descricao="",
            extra_anomalies=rec_anomalies,
            anomaly_counts=anomaly_counts,
            raw_snippet=line,
            is_fixed_cents=is_fixed_cents,
        )
        if record is not None:
            records.append(record)
        elif q_rec is not None:
            quarantine.append(q_rec)

    return records, quarantine


def parse_excel_file(
    path: Path,
    anomaly_counts: Counter[str],
) -> tuple[list[ReceiptRecord], list[QuarantineRecord]]:
    """Parse multi-sheet Excel workbooks with variable headers, title rows, footers, and serial dates."""
    records: list[ReceiptRecord] = []
    quarantine: list[QuarantineRecord] = []
    arquivo = path.name

    wb = openpyxl.load_workbook(path, read_only=True, data_only=True)
    try:
        for sheet_name in wb.sheetnames:
            ws = wb[sheet_name]
            rows = list(ws.iter_rows(values_only=True))
            header_idx: int | None = None
            headers: list[str] = []

            for idx, r in enumerate(rows[:15]):
                norm = [str(c).strip().lower() if c is not None else "" for c in r]
                if sum(1 for cell in norm if cell in EXCEL_HEADER_TOKENS) >= 3:
                    header_idx = idx
                    headers = norm
                    break

            if header_idx is None:
                anomaly_counts["EXCEL_SKIPPED_AUX_SHEET"] += 1
                continue

            for offset, r in enumerate(rows[header_idx + 1 :], start=header_idx + 2):
                if all(c is None or str(c).strip() == "" for c in r):
                    continue
                first_non_empty = next(
                    (str(c).strip() for c in r if c is not None and str(c).strip()),
                    "",
                )
                if first_non_empty.lower().startswith("total"):
                    anomaly_counts["EXCEL_IGNORED_FOOTER_ROW"] += 1
                    continue

                row_map = dict(zip(headers, r))
                proto_raw = row_map.get("protocolo") if "protocolo" in row_map else row_map.get("id")
                dt_raw = (
                    row_map.get("data")
                    if "data" in row_map
                    else (row_map.get("dt. pagamento") if "dt. pagamento" in row_map else row_map.get("data_pgto"))
                )
                val_raw = (
                    row_map.get("valor")
                    if "valor" in row_map
                    else (row_map.get("valor (r$)") if "valor (r$)" in row_map else row_map.get("vlr"))
                )
                fav_raw = (
                    row_map.get("favorecido")
                    if "favorecido" in row_map
                    else (row_map.get("fornecedor") if "fornecedor" in row_map else row_map.get("razao_social"))
                )
                cnpj_raw = row_map.get("cnpj") if "cnpj" in row_map else row_map.get("cnpj/cpf")
                cc_raw = (
                    row_map.get("centro de custo")
                    if "centro de custo" in row_map
                    else (row_map.get("c. custo") if "c. custo" in row_map else row_map.get("cc"))
                )
                forma_raw = (
                    row_map.get("forma")
                    if "forma" in row_map
                    else (row_map.get("meio de pagamento") if "meio de pagamento" in row_map else row_map.get("tipo"))
                )
                conta_raw = (
                    row_map.get("conta destino")
                    if "conta destino" in row_map
                    else (row_map.get("dados bancários") if "dados bancários" in row_map else row_map.get("destino"))
                )
                via_raw = row_map.get("via") if "via" in row_map else row_map.get("emissão")

                forma_norm = normalize_forma(forma_raw)
                conta_masked = mask_bank_account(conta_raw, is_boleto=(forma_norm == "BOL"))

                record, q_rec = _build_record(
                    arquivo=arquivo,
                    origem_formato="excel",
                    ref=f"{sheet_name}!R{offset}",
                    proto_raw=proto_raw,
                    dt_raw=dt_raw,
                    val_raw=val_raw,
                    fav_raw=fav_raw,
                    cnpj_raw=cnpj_raw,
                    cc_raw=cc_raw,
                    forma_raw=forma_raw,
                    conta_masked=conta_masked,
                    via=parse_via(via_raw),
                    emitido_em=None,
                    descricao="",
                    extra_anomalies=[],
                    anomaly_counts=anomaly_counts,
                    raw_snippet=str(r)[:200],
                )
                if record is not None:
                    records.append(record)
                elif q_rec is not None:
                    quarantine.append(q_rec)
    finally:
        wb.close()

    return records, quarantine


def _build_record(
    *,
    arquivo: str,
    origem_formato: str,
    ref: str,
    proto_raw: Any,
    dt_raw: Any,
    val_raw: Any,
    fav_raw: Any,
    cnpj_raw: Any,
    cc_raw: Any,
    forma_raw: Any,
    conta_masked: str,
    via: int,
    emitido_em: Any,
    descricao: str,
    extra_anomalies: list[str],
    anomaly_counts: Counter[str],
    raw_snippet: str,
    is_fixed_cents: bool = False,
) -> tuple[ReceiptRecord | None, QuarantineRecord | None]:
    anomalies = list(extra_anomalies)

    proto, p_anoms = normalize_protocol(proto_raw)
    for a in p_anoms:
        anomaly_counts[a] += 1
        anomalies.append(a)

    if proto is None:
        return None, QuarantineRecord(
            arquivo=arquivo,
            origem_formato=origem_formato,
            linha_ou_ref=ref,
            motivo=p_anoms[0] if p_anoms else "INVALID_PROTOCOL",
            protocolo_bruto=str(proto_raw or "")[:60],
            snippet_sanitizado=_sanitize_snippet(raw_snippet),
        )

    fav_clean = clean_display_text(str(fav_raw or ""))
    fav_norm = normalize_text(fav_clean)
    if not fav_norm:
        anomaly_counts["MISSING_FAVORECIDO"] += 1
        return None, QuarantineRecord(
            arquivo=arquivo,
            origem_formato=origem_formato,
            linha_ou_ref=ref,
            motivo="MISSING_FAVORECIDO",
            protocolo_bruto=proto,
            snippet_sanitizado=_sanitize_snippet(raw_snippet),
        )

    dt_parsed, dt_anoms = parse_date(dt_raw, protocol=proto)
    for a in dt_anoms:
        anomaly_counts[a] += 1
        anomalies.append(a)

    val_cents, val_anoms = parse_money_cents(val_raw, is_fixed_cents=is_fixed_cents)
    for a in val_anoms:
        anomaly_counts[a] += 1
        anomalies.append(a)

    cnpj, cnpj_anoms = normalize_cnpj(cnpj_raw)
    for a in cnpj_anoms:
        anomaly_counts[a] += 1
        anomalies.append(a)

    cc = str(cc_raw).strip().upper() if cc_raw is not None and str(cc_raw).strip() else None
    if cc is None:
        anomaly_counts["MISSING_CENTRO_CUSTO"] += 1
        anomalies.append("MISSING_CENTRO_CUSTO")

    return (
        ReceiptRecord(
            protocolo=proto,
            arquivo=arquivo,
            origem_formato=origem_formato,
            data_pagamento=dt_parsed,
            valor_centavos=val_cents,
            favorecido=fav_clean,
            favorecido_normalizado=fav_norm,
            cnpj=cnpj,
            centro_custo=cc,
            forma_pagamento=normalize_forma(forma_raw),
            conta_destino_mascarada=conta_masked,
            via=via,
            emitido_em=emitido_em,
            descricao=descricao,
            anomalias_corrigidas=anomalies,
        ),
        None,
    )
