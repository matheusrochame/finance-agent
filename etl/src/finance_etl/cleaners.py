"""Deterministic field cleaners, normalizers, and bank data masking (Regra 4)."""

from __future__ import annotations

import datetime as dt
import re
import unicodedata
from decimal import Decimal, InvalidOperation
from typing import Any

EXCEL_EPOCH = dt.date(1899, 12, 30)

PT_MONTHS = {
    "jan": 1, "janeiro": 1,
    "fev": 2, "fevereiro": 2,
    "mar": 3, "marco": 3, "março": 3,
    "abr": 4, "abril": 4,
    "mai": 5, "maio": 5,
    "jun": 6, "junho": 6,
    "jul": 7, "julho": 7,
    "ago": 8, "agosto": 8,
    "set": 9, "setembro": 9,
    "out": 10, "outubro": 10,
    "nov": 11, "novembro": 11,
    "dez": 12, "dezembro": 12,
}

PROTO_RE = re.compile(r"^\s*PAG[- ]?(\d{4})[- ]?(\d{6})\s*$", re.IGNORECASE)
ISO_DATE_RE = re.compile(r"^(\d{4})-(\d{2})-(\d{2})$")
BR_DATE_RE = re.compile(r"^(\d{1,2})/(\d{1,2})/(\d{2,4})$")
PT_TEXT_DATE_RE = re.compile(r"^(\d{1,2})[- /]([a-zA-ZçÇ]{3,9})[- /](\d{2,4})$")
COMPACT_DATE_RE = re.compile(r"^(\d{4})(\d{2})(\d{2})$")
DIGITS_RE = re.compile(r"\D+")
WS_RE = re.compile(r"\s+")


def normalize_text(value: str | None) -> str:
    """Uppercase, strip accents, and collapse whitespace for deterministic & pg_trgm search."""
    if not value:
        return ""
    decomposed = unicodedata.normalize("NFKD", value)
    ascii_only = "".join(ch for ch in decomposed if not unicodedata.combining(ch))
    return WS_RE.sub(" ", ascii_only).strip().upper()


def clean_display_text(value: str | None) -> str:
    """Trim and collapse repeated internal spaces while preserving original accents/casing."""
    if not value:
        return ""
    return WS_RE.sub(" ", value).strip()


def normalize_protocol(raw: Any) -> tuple[str | None, list[str]]:
    """Normalize protocol strings (including hyphenless fixed-width) to PAG-YYYY-NNNNNN."""
    if raw is None:
        return None, ["MISSING_PROTOCOL"]
    text = str(raw).strip()
    if not text:
        return None, ["MISSING_PROTOCOL"]
    m = PROTO_RE.match(text)
    if not m:
        return None, ["INVALID_PROTOCOL_FORMAT"]
    canonical = f"PAG-{m.group(1)}-{m.group(2)}"
    anomalies: list[str] = []
    if canonical != text:
        anomalies.append("NORMALIZED_PROTOCOL_FORMAT")
    return canonical, anomalies


def normalize_cnpj(raw: Any) -> tuple[str | None, list[str]]:
    """Normalize CNPJ to 99.999.999/9999-99 when 14 digits are present."""
    if raw is None:
        return None, ["MISSING_CNPJ"]
    text = str(raw).strip()
    if not text:
        return None, ["MISSING_CNPJ"]
    digits = DIGITS_RE.sub("", text)
    if len(digits) != 14:
        return None, ["INVALID_CNPJ_LENGTH"]
    formatted = f"{digits[:2]}.{digits[2:5]}.{digits[5:8]}/{digits[8:12]}-{digits[12:]}"
    anomalies: list[str] = []
    if formatted != text:
        anomalies.append("NORMALIZED_CNPJ_FORMAT")
    return formatted, anomalies


def parse_money_cents(raw: Any, *, is_fixed_cents: bool = False) -> tuple[int | None, list[str]]:
    """Parse monetary values from float, int, BR string ('R$ 1.234,56'), US string, or fixed cents."""
    if raw is None:
        return None, ["MISSING_VALOR"]

    if is_fixed_cents:
        text = str(raw).strip()
        if not text or not text.isdigit():
            return None, ["INVALID_FIXED_VALOR"]
        cents = int(text)
        if cents <= 0:
            return None, ["NON_POSITIVE_VALOR"]
        return cents, []

    if isinstance(raw, bool):
        return None, ["INVALID_VALOR_TYPE"]

    if isinstance(raw, (int, float)):
        if raw <= 0:
            return None, ["NON_POSITIVE_VALOR"]
        cents = int((Decimal(str(raw)) * 100).quantize(Decimal("1")))
        return cents, []

    text = str(raw).strip()
    if not text:
        return None, ["MISSING_VALOR"]

    cleaned = text.replace("R$", "").replace("r$", "").replace(" ", "").strip()
    if not cleaned:
        return None, ["MISSING_VALOR"]

    anomalies: list[str] = []
    negative = cleaned.startswith("-")
    if negative:
        return None, ["NON_POSITIVE_VALOR"]

    # Determine decimal separator:
    # - Both '.' and ',': whichever appears last is decimal separator
    # - Only ',': BR decimal separator (e.g., 5073,90)
    # - Only '.': US decimal separator if 1-2 digits after last dot, else thousands separator
    if "," in cleaned and "." in cleaned:
        if cleaned.rfind(",") > cleaned.rfind("."):
            normalized = cleaned.replace(".", "").replace(",", ".")
        else:
            normalized = cleaned.replace(",", "")
    elif "," in cleaned:
        normalized = cleaned.replace(",", ".")
    elif "." in cleaned:
        parts = cleaned.split(".")
        if len(parts) == 2 and len(parts[1]) <= 2:
            normalized = cleaned
        else:
            normalized = cleaned.replace(".", "")
    else:
        normalized = cleaned

    try:
        dec = Decimal(normalized)
    except InvalidOperation:
        return None, ["UNPARSEABLE_VALOR"]

    cents = int((dec * 100).quantize(Decimal("1")))
    if cents <= 0:
        return None, ["NON_POSITIVE_VALOR"]
    return cents, anomalies


def parse_date(raw: Any, *, protocol: str | None = None) -> tuple[dt.date | None, list[str]]:
    """Parse dates from datetime, date, Excel serial int, ISO, BR, PT month text, or YYYYMMDD."""
    if raw is None:
        return None, ["MISSING_DATE"]

    anomalies: list[str] = []
    parsed: dt.date | None = None

    if isinstance(raw, dt.datetime):
        parsed = raw.date()
    elif isinstance(raw, dt.date):
        parsed = raw
    elif isinstance(raw, (int, float)) and not isinstance(raw, bool):
        serial = int(raw)
        if 30000 <= serial <= 70000:
            parsed = EXCEL_EPOCH + dt.timedelta(days=serial)
            anomalies.append("NORMALIZED_EXCEL_SERIAL_DATE")
        else:
            return None, ["INVALID_DATE_SERIAL"]
    else:
        text = str(raw).strip()
        if not text:
            return None, ["MISSING_DATE"]

        if text.isdigit() and len(text) == 5:
            serial = int(text)
            if 30000 <= serial <= 70000:
                parsed = EXCEL_EPOCH + dt.timedelta(days=serial)
                anomalies.append("NORMALIZED_EXCEL_SERIAL_DATE")
        elif m := ISO_DATE_RE.match(text):
            parsed = _safe_date(int(m.group(1)), int(m.group(2)), int(m.group(3)))
        elif m := COMPACT_DATE_RE.match(text):
            parsed = _safe_date(int(m.group(1)), int(m.group(2)), int(m.group(3)))
        elif m := BR_DATE_RE.match(text):
            day, month, year = int(m.group(1)), int(m.group(2)), int(m.group(3))
            if year < 100:
                year += 2000
                anomalies.append("NORMALIZED_TWO_DIGIT_YEAR")
            parsed = _safe_date(year, month, day)
            # Handle swapped MM/DD/YYYY if day > 12 failed
            if parsed is None and month > 12 and day <= 12:
                parsed = _safe_date(year, day, month)
                if parsed is not None:
                    anomalies.append("RECOVERED_SWAPPED_MONTH_DAY")
        elif m := PT_TEXT_DATE_RE.match(text):
            day = int(m.group(1))
            mon_key = m.group(2).lower()
            year = int(m.group(3))
            if year < 100:
                year += 2000
                anomalies.append("NORMALIZED_TWO_DIGIT_YEAR")
            month = PT_MONTHS.get(mon_key)
            if month is not None:
                parsed = _safe_date(year, month, day)

    if parsed is None:
        return None, ["INVALID_DATE"]

    # Cross-check year drift against protocol year (e.g., 2027-10-14 with PAG-2026-139307)
    if protocol and protocol.startswith("PAG-"):
        try:
            proto_year = int(protocol[4:8])
            if parsed.year != proto_year and abs(parsed.year - proto_year) <= 2:
                repaired = _safe_date(proto_year, parsed.month, parsed.day)
                if repaired is not None:
                    parsed = repaired
                    anomalies.append("RECOVERED_DATE_YEAR_FROM_PROTOCOL")
        except ValueError:
            pass

    return parsed, anomalies


def _safe_date(year: int, month: int, day: int) -> dt.date | None:
    try:
        return dt.date(year, month, day)
    except ValueError:
        return None


def parse_via(raw: Any, *, is_segunda_via_tag: bool = False) -> int:
    """Parse receipt edition (1 = original, 2 = 2ª via)."""
    if is_segunda_via_tag:
        return 2
    if raw is None:
        return 1
    text = str(raw).strip().lower()
    if text in {"2", "2a", "2ª", "2ª via", "2a via", "segunda via", "segundavia"} or text.startswith("2"):
        return 2
    return 1


def normalize_forma(raw: Any) -> str:
    """Normalize payment method to PIX, TED, BOL, or raw uppercase."""
    if not raw:
        return ""
    norm = normalize_text(str(raw))
    if "PIX" in norm:
        return "PIX"
    if "TED" in norm:
        return "TED"
    if "BOL" in norm:
        return "BOL"
    return norm[:20]


def mask_bank_account(raw: Any, *, is_boleto: bool = False) -> str:
    """Apply Regra 4 at ingestion: omit barcodes completely and show at most last 4 account digits."""
    if raw is None:
        return ""
    text = str(raw).strip()
    if not text:
        return ""
    upper = text.upper()
    if is_boleto or upper.startswith("BOL:") or (len(DIGITS_RE.sub("", text)) >= 35):
        return "[BOLETO_OMITIDO]"
    digits = DIGITS_RE.sub("", text)
    if len(digits) <= 4:
        return f"****{digits}" if digits else ""
    return f"****{digits[-4:]}"


def parse_emitido_em(raw: Any) -> dt.datetime | None:
    """Parse optional second-via issuance timestamp."""
    if not raw:
        return None
    text = str(raw).strip()
    if not text:
        return None
    for fmt in ("%Y-%m-%dT%H:%M:%S%z", "%Y-%m-%dT%H:%M:%S", "%Y-%m-%d %H:%M:%S", "%Y-%m-%d", "%d/%m/%Y"):
        try:
            parsed = dt.datetime.strptime(text, fmt)
            if parsed.tzinfo is None:
                parsed = parsed.replace(tzinfo=dt.timezone.utc)
            return parsed
        except ValueError:
            continue
    return None
