# AIDataWrite 0.3.0 — договоры контрагентов из Python

Для прямого вызова HTTP-сервиса расширения достаточно Python 3.10+ и
стандартной библиотеки. `requests`, Go/MCP и клиент 1С не нужны. Сценарий
создаёт договор у существующего контрагента, затем добавляет по одной
строке в `бит_СтатьиОборотов` отдельными операциями.

## 1. Подготовьте данные и доступ

Скопируйте JSON-шаблоны `create.json` / `row-1.json` из
[руководства 1С](1C-DEVELOPER-GUIDE.md#договоры-контрагентов-запросы-для-обоих-примеров).
Используйте согласованную тестовую публикацию, реального пользователя ИБ,
уникальное тестовое имя и существующие ссылки из той же базы. `reference`
для строки берётся из результата **нового** договора. Проверьте `/ping/`,
`/info/` и [схему метаданных](1C-DEVELOPER-GUIDE.md#первый-запрос-и-диагностика).

```bash
export AIDW_BASE='https://1c.example/demo/hs/ai-data-write'
export AIDW_USER='<пользователь ИБ>'
read -rs -p 'Пароль 1С: ' AIDW_PASSWORD; printf '\n'
export AIDW_PASSWORD
```

Для приложения берите пароль из защищённого хранилища. TLS проверяется;
пример не следует редиректам и не повторяет HTTP-запросы автоматически.

## 2. Сохраните пример как `contract.py`

Без `--apply` выводится только план: бизнес-данные не меняются, служебный
план в 1С сохраняется. В режиме записи скрипт получает свежий preview и
ждёт ручного `APPLY`. План может содержать бизнес-значения — не направляйте
вывод в общий лог. Непустой `plan.skipped` останавливает запись в примере.

```python
from __future__ import annotations

import argparse
import base64
from http.client import HTTPSConnection
import json
import os
from pathlib import Path
import re
import sys
from urllib.parse import urlsplit
from uuid import uuid4


def call_api(path: str, payload: dict | None = None) -> dict:
    base = urlsplit(os.environ["AIDW_BASE"].rstrip("/"))
    user, password = os.environ["AIDW_USER"], os.environ["AIDW_PASSWORD"]
    if (base.scheme != "https" or not base.hostname
            or not base.path.endswith("/hs/ai-data-write")
            or base.username is not None or base.password is not None
            or base.query or base.fragment or not user or not password):
        raise ValueError("Настройте HTTPS AIDW_BASE, AIDW_USER и AIDW_PASSWORD.")
    auth = base64.b64encode(f"{user}:{password}".encode("utf-8")).decode("ascii")
    headers = {"Accept": "application/json", "Authorization": "Basic " + auth}
    body = None
    if payload is not None:
        headers["Content-Type"] = "application/json; charset=utf-8"
        body = json.dumps(payload, ensure_ascii=False, allow_nan=False).encode("utf-8")
    http = HTTPSConnection(base.hostname, base.port, timeout=60)
    try:
        http.request("GET" if body is None else "POST", base.path + path, body, headers)
        response = http.getresponse()
        code = response.status
        try:
            doc = json.loads(response.read())
        except (ValueError, UnicodeError) as exc:
            raise RuntimeError(f"HTTP {code}: ответ не JSON.") from exc
    finally:
        http.close()
    if not isinstance(doc, dict):
        raise RuntimeError(f"HTTP {code}: ответ не JSON-объект.")
    if code != 200 or doc.get("success") is not True:
        error = doc.get("error") or {}
        raise RuntimeError(f"HTTP {code}: {error.get('code') or doc.get('code', 'unexpected_response')}.")
    return doc


def committed(doc: dict, op: str, kind: str) -> bool:
    return (doc.get("operationId") == op and doc.get("operationKind") == kind
            and doc.get("status") == "applied" and doc.get("final") is True
            and doc.get("mutation") == "committed"
            and (doc.get("audit") or {}).get("outcome") == "applied"
            and isinstance(doc.get("result"), dict))


def is_uuid(value: object) -> bool:
    return isinstance(value, str) and re.fullmatch(r"[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}", value) is not None


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("request", type=Path, help="JSON-файл одной операции")
    parser.add_argument("--apply", action="store_true", help="запись после ручной проверки плана")
    args = parser.parse_args()
    recovery = None
    try:
        request = json.loads(args.request.read_text(encoding="utf-8"))
        kind, p = request["operationKind"], request["parameters"]
        target = "Справочник.ДоговорыКонтрагентов"
        if (p.get("target") != target or kind not in {"object.create", "catalog.row.add"}
                or (kind == "object.create" and (p.get("mode"), p.get("objectKind")) != ("ordinary", "element"))
                or (kind == "catalog.row.add" and p.get("tabularSection") != "бит_СтатьиОборотов")):
            raise ValueError("Допустимо только создание договора в ordinary или добавление строки бит_СтатьиОборотов.")
        preview = call_api("/v1/operations/preview/", request)
        op, token, plan = preview["operationId"], preview["previewToken"], preview["plan"]
        pre = plan.get("precondition") or {}
        if (not is_uuid(op) or not isinstance(token, str) or not token or preview.get("status") != "previewed"
                or preview.get("operationKind") != kind or plan.get("target") != target
                or plan.get("mode") != "ordinary"
                or (kind == "catalog.row.add" and (pre.get("reference") != p["reference"]
                    or pre.get("tabularSection") != p["tabularSection"]))):
            raise RuntimeError("Получен неожиданный план; записи нет.")
        print(json.dumps(plan, ensure_ascii=False, indent=2))
        if not args.apply:
            return 0
        if plan.get("skipped"):
            raise RuntimeError("Есть пропущенные поля. Проверьте запрос; apply не вызван.")
        if input("Проверьте цель, значения и ссылку плана. Для записи введите APPLY: ").strip() != "APPLY":
            return 0
        recovery = f"/v1/operations/{op}/"
        print(f"Сохраните ссылку для сверки статуса: {recovery}", file=sys.stderr, flush=True)
        applied = call_api("/v1/operations/apply/", {
            "schemaVersion": 1, "operationId": op, "previewToken": token,
            "idempotencyKey": str(uuid4()),
        })
        status = call_api(recovery)
        if (not committed(applied, op, kind) or not committed(status, op, kind)
                or applied["result"] != status["result"] or applied["audit"] != status["audit"]):
            raise RuntimeError("Запись и сохранённый результат не подтверждены.")
        result = status["result"]
        ref, row = result.get("reference") or {}, result.get("rowNumber")
        if (result.get("target") != target or ref.get("type") != "СправочникСсылка.ДоговорыКонтрагентов"
                or not is_uuid(ref.get("value"))
                or (kind == "catalog.row.add" and (ref != p["reference"]
                    or result.get("tabularSection") != p["tabularSection"] or type(row) is not int or row < 1))):
            raise RuntimeError("Неожиданная ссылка, табличная часть или номер строки в результате.")
        summary = {"operationId": op, "status": "applied", "mutation": "committed",
                   "reference": ref}
        if kind == "catalog.row.add":
            summary["rowNumber"] = row
        print(json.dumps(summary, ensure_ascii=False))
        return 0
    except Exception as exc:
        print(f"{type(exc).__name__}: {exc}", file=sys.stderr)
        if recovery is not None:
            print(f"Не повторяйте apply. Сначала GET {recovery} тем же пользователем и независимое чтение.",
                  file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
```

## 3. Запустите пример и проверьте данные

```bash
python3 contract.py create.json          # только preview
python3 contract.py create.json --apply  # свежий preview, затем ручное APPLY
```

После `applied/committed` скопируйте возвращённый `reference` целиком в
`row-1.json` → `parameters.reference`. Сначала независимо подтвердите
владельца нового договора и отсутствие строк. Затем:

```bash
python3 contract.py row-1.json --apply
```

Сверьте строку №1 [независимым запросом](1C-DEVELOPER-GUIDE.md#независимая-сверка).
Для второй строки сделайте `row-2.json` на ту же ссылку с другой подходящей
парой и выполните `python3 contract.py row-2.json --apply`. Убедитесь, что
первая строка не изменилась и добавилась вторая. Сценарий не является одной
транзакцией: отказ добавления не удалит уже созданный договор или первую строку.

При таймауте, ошибке или несовпадении результата не повторяйте apply и не
запускайте весь сценарий заново. По пути из вывода получите сохранённый
статус той же учётной записью:

```bash
curl --silent --show-error --user "$AIDW_USER" \
  "$AIDW_BASE/v1/operations/<operationId>/"
```

Сверьте статус и независимо прочитайте данные. `unknown` не означает
откат. После работы выполните `unset AIDW_PASSWORD`. См.
[жизненный цикл операции](HTTP-API.md#7-preview--apply--status).
