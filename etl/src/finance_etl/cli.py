"""CLI entrypoint for Fluxo A (finance-etl)."""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

from finance_etl.pipeline import run_etl


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(prog="finance-etl", description="Fluxo A: Saneamento e carga de comprovantes")
    sub = parser.add_subparsers(dest="command", required=True)

    run_cmd = sub.add_parser("run", help="Processa os 175 arquivos legados, gera relatório e carrega no PostgreSQL")
    run_cmd.add_argument("--data-dir", type=Path, required=True, help="Diretório contendo centros_de_custo.xlsx e comprovantes/")
    run_cmd.add_argument("--database-url", type=str, default=None, help="DSN PostgreSQL (omitir para dry-run sem banco)")
    run_cmd.add_argument("--report-dir", type=Path, required=True, help="Diretório de saída do Relatório de Qualidade")

    args = parser.parse_args(argv)
    if args.command == "run":
        report = run_etl(args.data_dir, args.database_url, args.report_dir)
        print(json.dumps(report, indent=2, ensure_ascii=False))
        return 0
    return 1


if __name__ == "__main__":
    sys.exit(main())
