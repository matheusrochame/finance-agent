"""Synthetic unit tests for Fluxo A (Python 3.15 ETL & Data Quality)."""

from __future__ import annotations

import datetime as dt
from collections import Counter
from pathlib import Path

import openpyxl

from finance_etl.cleaners import (
    mask_bank_account,
    normalize_cnpj,
    normalize_protocol,
    parse_date,
    parse_money_cents,
)
from finance_etl.models import CostCenter, ReceiptRecord, Supplier
from finance_etl.parsers import parse_excel_file, parse_txt_file, parse_xml_file
from finance_etl.pipeline import enrich_and_deduplicate


def test_cleaners_money_and_dates() -> None:
    assert parse_money_cents("R$ 26.713,30")[0] == 2671330
    assert parse_money_cents("5941.69")[0] == 594169
    assert parse_money_cents("5073,90")[0] == 507390
    assert parse_money_cents("0000000816588", is_fixed_cents=True)[0] == 816588
    assert parse_money_cents(12004.41)[0] == 1200441
    assert parse_money_cents(None)[0] is None

    assert parse_date("07-jan-2026")[0] == dt.date(2026, 1, 7)
    assert parse_date("06/02/26")[0] == dt.date(2026, 2, 6)
    assert parse_date(46133)[0] == dt.date(2026, 4, 21)
    d, anoms = parse_date("20271014", protocol="PAG-2026-139307")
    assert d == dt.date(2026, 10, 14)
    assert "RECOVERED_DATE_YEAR_FROM_PROTOCOL" in anoms

    assert normalize_protocol("PAG2026139293")[0] == "PAG-2026-139293"
    assert normalize_cnpj("99300172000100")[0] == "99.300.172/0001-00"


def test_mask_bank_account_rule4() -> None:
    assert mask_bank_account("341/1367/28507-2") == "****5072"
    assert mask_bank_account("BOL:06536807430339161399155682806015866738413965314") == "[BOLETO_OMITIDO]"
    assert mask_bank_account("27321216251602049680340661525918481134145421638", is_boleto=True) == "[BOLETO_OMITIDO]"


def test_xml_recovery_unescaped_amp_unclosed_tag_and_nested_pagamento(tmp_path: Path) -> None:
    xml_content = """<?xml version="1.0" encoding="UTF-8"?>
<comprovantes>
  <pagamento>
    <protocolo>PAG-2026-000001</protocolo>
    <dataPagamento>07-jan-2026</dataPagamento>
    <valor>R$ 1.250,00</valor>
    <tipo>PIX</tipo>
    <favorecido><nome>Alpha & Beta Ltda</nome><cnpj>99.000.001/0001-00</cnpj></favorecido>
    <contaDestino banco="001" agencia="1234" conta="56789-0"/>
    <centroCusto>CC-MKT-01</centroCusto>
  <pagamento>
    <protocolo>PAG-2026-000002</protocolo>
    <dataPagamento>2026-01-08</dataPagamento>
    <valor>500.00</valor>
    <tipo>TED</tipo>
    <favorecido><nome>Gamma S.A.</nome><cnpj>99.000.002/0001-00</cnpj></favorecido>
    <contaDestino banco="237" agencia="1111" conta="99999-1"/>
    <centroCusto>CC-TEC-01</centroCusto>
    <segundaVia emitido="2026-01-10T10:00:00"/>
  </pagamento>
  <Registro protocolo="PAG-2026-000003" data="09/01/26" vlr="3.000,50" forma="Boleto" via="2"><Fav cnpj="99.000.003/0001-00">Delta ME</Fav><CC>CC-JUR-01<CodBarras>12345678901234567890123456789012345678901234567</CodBarras></Registro>
</comprovantes>
"""
    p = tmp_path / "malformed_test.xml"
    p.write_text(xml_content, encoding="utf-8")
    counts: Counter[str] = Counter()
    recs, quar = parse_xml_file(p, counts)
    assert len(quar) == 0
    assert {r.protocolo for r in recs} == {"PAG-2026-000001", "PAG-2026-000002", "PAG-2026-000003"}
    by_p = {r.protocolo: r for r in recs}
    assert by_p["PAG-2026-000001"].favorecido == "Alpha & Beta Ltda"
    assert by_p["PAG-2026-000002"].via == 2
    assert by_p["PAG-2026-000003"].centro_custo == "CC-JUR-01"
    assert by_p["PAG-2026-000003"].conta_destino_mascarada == "[BOLETO_OMITIDO]"


def test_txt_recovery_all_three_layouts(tmp_path: Path) -> None:
    # Semicolon with cp1252 + missing delimiter
    semi = tmp_path / "semi.txt"
    semi.write_bytes(
        (
            "protocolo;data;valor;favorecido;cnpj;centro_custo;forma;conta_destino;via\n"
            "PAG-2026-000010;08-jun-2026;R$ 4.101,12Cobalto S.A.;99.301.325/0001-00;CC-MKT-01;Transferência PIX;341/1367/28507-2;1\n"
            "PAG-2026-000011;10-jun-2026R$ 3.983,05;Avenida ME;99.300.782/0001-00;CC-TEC-01;TED;001/1111/22222-3;2\n"
        ).encode("cp1252")
    )
    counts: Counter[str] = Counter()
    recs, quar = parse_txt_file(semi, counts)
    assert len(recs) == 2 and len(quar) == 0
    assert recs[0].valor_centavos == 410112 and recs[0].favorecido == "Cobalto S.A."
    assert recs[1].data_pagamento == dt.date(2026, 6, 10) and recs[1].valor_centavos == 398305 and recs[1].via == 2

    # Pipe with extra || and TOTAL footer
    pipe = tmp_path / "pipe.txt"
    pipe.write_text(
        "2026-07-02||Cedro EPP|99.300.655/0001-00|8297,51|PIX|CC-MKT-01|PAG-2026-000012|1|001/1706/12631-5\n"
        "TOTAL|1|8297.51\n",
        encoding="utf-8",
    )
    recs_p, quar_p = parse_txt_file(pipe, counts)
    assert len(recs_p) == 1 and len(quar_p) == 0
    assert recs_p[0].protocolo == "PAG-2026-000012"

    # Fixed width valid + truncated
    fixed = tmp_path / "fixed.txt"
    valid_line = (
        "20261014"
        + "0000000816588"
        + "99300172000100"
        + "BRISA MANUTENCAO LTDA".ljust(40)
        + "CC-TEC-01 "
        + "PAG2026139293 "
        + "PIX"
        + "1"
    )
    assert len(valid_line) == 103
    fixed.write_text(valid_line + "\n" + valid_line[:60] + "\n", encoding="utf-8")
    recs_f, quar_f = parse_txt_file(fixed, counts)
    assert len(recs_f) == 1 and len(quar_f) == 1
    assert recs_f[0].protocolo == "PAG-2026-139293" and recs_f[0].valor_centavos == 816588


def test_excel_parser_serial_date_aux_sheet_and_footer(tmp_path: Path) -> None:
    wb = openpyxl.Workbook()
    ws = wb.active
    ws.title = "Abr-26"
    ws.append(["Relatório de pagamentos"])
    ws.append([None, None])
    ws.append(["ID", "Dt. Pagamento", "Valor (R$)", "Fornecedor", "CNPJ/CPF", "C. Custo", "Meio de pagamento", "Dados bancários", "Emissão"])
    ws.append(["PAG-2026-000020", 46133, 1200.50, "Teste Ltda", "99.100.200/0001-00", "CC-MKT-01", "PIX", "001/1234/99887-6", "2ª via"])
    ws.append(["Total", None, 1200.50])
    aux = wb.create_sheet("aux")
    aux.append(["forma", "codigo"])
    aux.append(["Pix", "PIX"])
    p = tmp_path / "planilha.xlsx"
    wb.save(p)

    counts: Counter[str] = Counter()
    recs, quar = parse_excel_file(p, counts)
    assert len(recs) == 1 and len(quar) == 0
    assert recs[0].data_pagamento == dt.date(2026, 4, 21)
    assert recs[0].via == 2
    assert counts["EXCEL_SKIPPED_AUX_SHEET"] == 1
    assert counts["EXCEL_IGNORED_FOOTER_ROW"] == 1


def test_enrich_rule2_fallback_and_rule3_second_via_precedence() -> None:
    ccs = {
        "CC-MKT-01": CostCenter("CC-MKT-01", "Marketing", "Marketing", "não", False),
        "CC-RH-02": CostCenter("CC-RH-02", "Folha de pagamento", "RH", "sim (RH e Finanças)", True),
    }
    sups = {
        "99.100.200/0001-00": Supplier("99.100.200/0001-00", "Agência Teste Ltda", "AGENCIA TESTE LTDA", "CC-MKT-01"),
    }
    r1 = ReceiptRecord(
        protocolo="PAG-2026-000099",
        arquivo="via1.xml",
        origem_formato="xml",
        data_pagamento=dt.date(2026, 5, 1),
        valor_centavos=50000,
        favorecido="Agência Teste Ltda",
        favorecido_normalizado="AGENCIA TESTE LTDA",
        cnpj="99.100.200/0001-00",
        centro_custo=None,  # Missing -> must fallback to CC-MKT-01!
        via=1,
    )
    r2 = ReceiptRecord(
        protocolo="PAG-2026-000099",
        arquivo="via2.xlsx",
        origem_formato="excel",
        data_pagamento=dt.date(2026, 5, 1),
        valor_centavos=None,  # Missing on via2 -> must backfill from via1!
        favorecido="Agência Teste Ltda",
        favorecido_normalizado="AGENCIA TESTE LTDA",
        cnpj="99.100.200/0001-00",
        centro_custo="CC-MKT-01",
        via=2,
    )
    counts: Counter[str] = Counter()
    stats = enrich_and_deduplicate([r1, r2], ccs, sups, counts)
    assert stats["second_via_winners"] == 1
    assert r2.is_canonical is True
    assert r1.is_canonical is False
    assert r2.valor_centavos == 50000
    assert r1.centro_custo == "CC-MKT-01" and r1.centro_custo_inferido is True
