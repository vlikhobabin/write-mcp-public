# AIDataWrite — HTTP-клиент на Python

Нужны Python 3.10+ и стандартная библиотека. Быстрый старт создаёт договор у
существующего контрагента и дописывает строки ТЧ отдельными операциями. Тот
же клиент подходит для остальных форм preview текущих исходников; доступность
проверяйте на своей сборке, а не по номеру версии. См. [границы проверок](1C-DEVELOPER-GUIDE.md#какую-сборку-описывает-руководство).

## 1. Подготовьте данные и доступ

Скопируйте `create.json` и `row-1.json` из
[быстрого старта 1С](1C-DEVELOPER-GUIDE.md#договоры-контрагентов-запросы-для-обоих-примеров).
Используйте согласованную тестовую публикацию, уникальное тестовое имя и
существующие опорные ссылки из той же ИБ. `reference` для строки получите
только после создания нового договора. Проверьте `/ping/`, `/info/` и
[метаданные цели](1C-DEVELOPER-GUIDE.md#первый-запрос-и-диагностика): в
`directHttp` должно быть нужное семейство, а точные имена и типы — в схеме
подключённой ИБ. Метаданные не возвращают текущие значения и не дают прав.

```bash
export AIDW_BASE='https://1c.example/demo/hs/ai-data-write'
export AIDW_USER='<пользователь ИБ>'
read -rs -p 'Пароль 1С: ' AIDW_PASSWORD; printf '\n'
export AIDW_PASSWORD
```

Для приложения получайте пароль из защищённого хранилища. Не храните его в
коде, JSON или истории команд. Пример проверяет TLS, не использует env-proxy,
не следует редиректам и не повторяет HTTP-запросы автоматически. Используйте
приватный терминал: план и результат могут содержать бизнес-значения.

## 2. Сохраните клиент как `contract.py`

Команда без `--apply` выводит план и не пишет бизнес-данные (служебная запись
preview сохраняется). `--apply` получает **свежий** preview, показывает план,
отказывается от записи при непустом `skipped` и ждёт ввода `APPLY`. До
отправки сохраните показанный `operationId`; токен и ключ не выводятся.

```python
from __future__ import annotations

import argparse
import base64
from http.client import HTTPException, HTTPSConnection
import json
import os
from pathlib import Path
import re
import sys
from urllib.parse import urlsplit
from uuid import uuid4


class ApiError(Exception):
    pass


def show(doc: dict) -> None:
    print(json.dumps(doc, ensure_ascii=False, indent=2), flush=True)


def is_uuid(value: object) -> bool:
    return isinstance(value, str) and re.fullmatch(
        r"[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}", value,
    ) is not None


def call_api(path: str, body: bytes | None = None) -> dict:
    base = urlsplit(os.environ.get("AIDW_BASE", "").rstrip("/"))
    user, password = os.environ.get("AIDW_USER"), os.environ.get("AIDW_PASSWORD")
    if (base.scheme != "https" or not base.hostname
            or not base.path.endswith("/hs/ai-data-write")
            or base.username is not None or base.password is not None
            or base.query or base.fragment or not user or not password or ":" in user):
        raise ApiError("Настройте HTTPS AIDW_BASE, AIDW_USER и AIDW_PASSWORD.")
    auth = base64.b64encode(f"{user}:{password}".encode("utf-8")).decode("ascii")
    headers = {"Accept": "application/json", "Authorization": "Basic " + auth}
    if body is not None:
        headers["Content-Type"] = "application/json; charset=utf-8"
    http = HTTPSConnection(base.hostname, base.port, timeout=60)
    try:
        http.request("GET" if body is None else "POST", base.path + path, body, headers)
        response = http.getresponse()
        code = response.status
        raw = response.read(1_048_577)
    except (OSError, HTTPException) as exc:
        raise ApiError("Сетевая ошибка или таймаут.") from exc
    finally:
        http.close()
    if len(raw) > 1_048_576:
        raise ApiError(f"HTTP {code}: превышен предел ответа.")
    try:
        doc = json.loads(raw)
    except (ValueError, UnicodeError) as exc:
        raise ApiError(f"HTTP {code}: ответ не JSON.") from exc
    if not isinstance(doc, dict):
        raise ApiError(f"HTTP {code}: ответ не JSON-объект.")
    if code != 200 or doc.get("success") is not True:
        error = doc.get("error")
        tag = error.get("code") if isinstance(error, dict) else doc.get("code")
        if not isinstance(tag, str) or re.fullmatch(r"[a-z_]{1,48}", tag) is None:
            tag = "unexpected_response"
        raise ApiError(f"HTTP {code}: {tag}.")
    return doc


def get_status(operation_id: str) -> dict:
    if not is_uuid(operation_id):
        raise ApiError("Нужен канонический UUID операции, не UUID объекта.")
    doc = call_api(f"/v1/operations/{operation_id}/")
    if doc.get("operationId") != operation_id or doc.get("schemaVersion") != 1:
        raise ApiError("Неожиданный ответ status.")
    return doc


def committed(doc: dict, op: str, kind: str, version: int, target: str) -> bool:
    result, audit = doc.get("result"), doc.get("audit")
    return (doc.get("operationId") == op and doc.get("operationKind") == kind
            and doc.get("schemaVersion") == 1 and doc.get("descriptorVersion") == version
            and doc.get("status") == "applied" and doc.get("final") is True
            and doc.get("mutation") == "committed"
            and isinstance(audit, dict) and audit.get("outcome") == "applied"
            and isinstance(result, dict) and result.get("target") == target)


def main() -> int:
    parser = argparse.ArgumentParser()
    source = parser.add_mutually_exclusive_group(required=True)
    source.add_argument("request", nargs="?", type=Path, help="JSON-файл одной операции")
    source.add_argument("--status", metavar="UUID", help="только GET, без preview и apply")
    parser.add_argument("--apply", action="store_true", help="запись после ручной проверки плана")
    args = parser.parse_args()
    if args.status is not None and args.apply:
        parser.error("--status нельзя сочетать с --apply")

    try:
        if args.status is not None:
            show(get_status(args.status))
            return 0  # GET успешен; это не подтверждение мутации

        raw = args.request.read_bytes()
        request = json.loads(raw.decode("utf-8"))
        if not isinstance(request, dict) or request.get("schemaVersion") != 1:
            raise ApiError("Ожидался JSON preview с schemaVersion: 1.")
        kind, params = request.get("operationKind"), request.get("parameters")
        target = params.get("target") if isinstance(params, dict) else None
        if not isinstance(kind, str) or not kind or not isinstance(target, str) or not target:
            raise ApiError("В preview нужны operationKind и parameters.target.")
        version = request.get("descriptorVersion", 1)

        preview = call_api("/v1/operations/preview/", raw)
        op, token, plan = (preview.get(k) for k in ("operationId", "previewToken", "plan"))
        if (not is_uuid(op) or not isinstance(token, str) or not token
                or preview.get("status") != "previewed" or preview.get("schemaVersion") != 1
                or preview.get("operationKind") != kind or preview.get("descriptorVersion") != version
                or not isinstance(plan, dict) or plan.get("target") != target
                or plan.get("mode") != params.get("mode", "ordinary")):
            raise ApiError("Получен неожиданный план; apply не вызван.")
        show(plan)
        if not args.apply:
            return 0
        if plan.get("skipped"):
            raise ApiError("Есть пропущенные поля; apply не вызван.")
        if input("Сверьте цель, предусловия и изменения. Для записи введите APPLY: ").strip() != "APPLY":
            return 0

        body = json.dumps({"schemaVersion": 1, "operationId": op,
                           "previewToken": token, "idempotencyKey": str(uuid4())}).encode("utf-8")
        print(f"Сохраните operationId: {op}", file=sys.stderr, flush=True)
        applied = None
        try:
            applied = call_api("/v1/operations/apply/", body)  # ровно один POST
        except ApiError as exc:
            print(f"Apply: {exc} Проверяем только GET status.", file=sys.stderr)
        try:
            status = get_status(op)
            show(status)
            if not committed(status, op, kind, version, target):
                raise ApiError("Сохранённый applied/committed не подтверждён.")
            if applied is not None and (
                not committed(applied, op, kind, version, target)
                or applied["result"] != status["result"] or applied["audit"] != status["audit"]
            ):
                raise ApiError("Расхождение apply и status.")
        except ApiError:
            print(f"Не повторяйте apply. Используйте --status {op} и независимое чтение.", file=sys.stderr)
            raise
        return 0
    except ApiError as exc:
        print(exc, file=sys.stderr)
    except (EOFError, OSError, ValueError):
        print("Проверьте настройки, JSON-файл или интерактивный ввод.", file=sys.stderr)
    return 1


if __name__ == "__main__":
    raise SystemExit(main())
```

## 3. Быстрый старт: договор и строки

```bash
python3 contract.py create.json          # только preview
python3 contract.py create.json --apply  # свежий preview, затем ручное APPLY
```

После `applied/committed` скопируйте `result.reference` целиком в `row-1.json`
→ `parameters.reference`. Убедитесь, что это ссылка нового договора, владелец
верен, а `бит_СтатьиОборотов` пуста. Затем:

```bash
python3 contract.py row-1.json --apply
```

Сверьте `result.rowNumber`, ссылку и ТЧ, а затем саму строку
[независимым запросом](1C-DEVELOPER-GUIDE.md#независимая-сверка). Для второй
строки сделайте `row-2.json` на ту же ссылку с другой подходящей парой
направления и статьи. Выполните `python3 contract.py row-2.json --apply`
только после сверки первой. Договор и строки — отдельные операции, не одна
транзакция. Отказ второй строки не откатывает первую или договор.

## 4. Другие операции с тем же клиентом

Из [канонических шаблонов 1С](1C-DEVELOPER-GUIDE.md#другие-формы-preview)
скопируйте **один** нужный JSON-блок в одноимённый UTF-8 файл. После сверки
метаданных замените синтетические значения и запустите, например,
`python3 contract.py accounting.json` только для preview. Добавляйте
`--apply` лишь при намерении применить проверенный план. Доступны примеры:

- `constant.json` — типизированная константа, `expectedValue`;
- `create.json`, `group-v2.json`, `row-update.json` — элемент, группа V2,
  строка ТЧ по selector (добавление — `row-1.json`);
- `document.json` — шапка и действие над ТЧ документа;
- `ir-record.json`, `ir-set.json` — полный ключ и ограниченный отбор
  независимого РС;
- `accumulation.json`, `accounting.json` — точный регистратор и полный
  `expectedRecords`, у РБ обе стороны субконто;
- `characteristic.json`, `account.json`, `calculation.json` — вид
  характеристики, счёт, вид расчёта;
- `exchange.json`, `process.json`, `task.json` — узел обмена, бизнес-процесс
  и задача без запуска обмена, маршрута или исполнения.

Можно генерировать файлы из Python. Ниже два самостоятельных тела preview:
сравнение значения константы и изменение записи по полному ключу. Это только
запись синтетических шаблонов **в локальные файлы**, не запрос к 1С.

```python
import json
from pathlib import Path


def save(name: str, kind: str, parameters: dict) -> None:
    request = {"schemaVersion": 1, "operationKind": kind, "parameters": parameters}
    Path(name).write_text(json.dumps(request, ensure_ascii=False, indent=2), encoding="utf-8")


save("constant.json", "constant.set", {
    "target": "Константа.ПримерФлаг",
    "expectedValue": {"set": True, "type": "Булево", "value": False},
    "value": {"type": "Булево", "value": True},
})
save("ir-record.json", "information_register.record.update", {
    "target": "РегистрСведений.ПримерТарифы", "mode": "ordinary",
    "key": {"Зона": {"type": "Строка", "value": "A"},
            "Период": {"type": "Дата", "value": "2026-01-15T00:00:00"}},
    "fields": {"Тариф": {"type": "Число", "value": "12.50"}},
})
```

У типизированного числа `"12.50"` — строка; не заменяйте её на `float`.
В полном ключе периодического РС передавайте все измерения и начало его
периода; отбор и набор — другая форма, не вариант `key`. В V2 числовая
`descriptorVersion: 2` находится в корне preview, не в `parameters`; для
остальных шаблонов версия неявная. `ordinary` передаётся только там, где он
предусмотрен конкретной формой; не переключайтесь на `load` при отказе.

## 5. Если ответ на apply неясен

После apply скрипт делает GET, в том числе при `409`, ошибке транспорта или
невалидном ответе. Таймаут не отменяет серверную операцию. Если нужно
продолжить проверку, та же учётная запись может сделать **только GET**:

```bash
python3 contract.py --status '<operationId из вывода>'
```

`previewed`/`in_progress` — не финал; `failed` означает подтверждённый откат,
`expired` — применение не принято, `unknown` — не успех и не откат.
`applied`/`committed` с результатом и аудитом — сохранённый результат операции,
не текущее состояние цели. Проверьте его
[независимым чтением](1C-DEVELOPER-GUIDE.md#что-читать-до-и-после-записи).
Не повторяйте apply и не запускайте сценарий заново для выяснения исхода.
После работы выполните `unset AIDW_PASSWORD`. См.
[контракт lifecycle](HTTP-API.md#7-preview--apply--status).
