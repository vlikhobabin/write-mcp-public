# Прямой HTTP API `AIDataWrite`

Справочник по маршрутам, допуску, типам и жизненному циклу HTTP-операций.

- Собранное расширение: [GitHub Release v0.2.0](https://github.com/vlikhobabin/write-mcp-public/releases/tag/v0.2.0).
- Установка и права: [руководство 1С](1C-DEVELOPER-GUIDE.md).
- Исходники маршрутов: [`src/HTTPServices/AIR_DataWrite.xml`](src/HTTPServices/AIR_DataWrite.xml),
  [`Ext/Module.bsl`](src/HTTPServices/AIR_DataWrite/Ext/Module.bsl).
- Схема метаданных: [`AIR_WriteMetadata`](src/CommonModules/AIR_WriteMetadata/Ext/Module.bsl);
  допуск: [`AIR_WriteAdmission`](src/CommonModules/AIR_WriteAdmission/Ext/Module.bsl).

## 1. Границы

Сервис предоставляет семь HTTP-методов: диагностику, схему метаданных
и preview/apply/status. Возможности текущей сборки и границы проверок —
в [руководстве 1С](1C-DEVELOPER-GUIDE.md). Примеры синтетические.

## 2. Подключение и безопасность

### 2.1. База и TLS

База включает корень `/hs/ai-data-write` и не оканчивается на `/`:

```bash
export AIDW_BASE='https://<host>/<публикация>/hs/ai-data-write'
export AIDW_USER='<пользователь ИБ>'
```

Сетевой контур — HTTPS с проверкой сертификата; TLS завершает публикация 1С.
Не отключайте проверку сертификата. HTTP без TLS допустим только для
локальной loopback-диагностики.

### 2.2. Basic Auth, `Use` и admission

- Basic Auth передаётся на каждом запросе; отдельного токена или
  `requestedUser` нет. `X-Correlation-Id` не аутентифицирует. Платформа может
  ответить `401`/`403` до BSL без JSON — это платформенный отказ.
- Нужен `Use` на конкретный метод. В поставке его даёт
  [`AIR_HTTPWrite`](src/Roles/AIR_HTTPWrite/Ext/Rights.xml), но подойдёт любая
  роль с `Use` на нужный метод; `Use` не даёт прав на бизнес-данные.
- Для metadata GET и preview/apply BSL требует фактического именованного
  пользователя с полноправностью по БСП
  (`Пользователи.ЭтоПолноправныйПользователь(Неопределено, Ложь, Ложь)`) в
  обычном контексте. `UsePrivilegedMode`, привилегированный сеанс и право
  `Администрирование` не заменяют её; запасной ветки нет. Отказ —
  `403 user_not_admitted`, если запрос дошёл до BSL.
- Preview/apply дополнительно проверяют права на цель и служебные записи;
  metadata GET читает только схему и не проверяет права на объекты. GET
  статуса после аутентификации отдаёт нераскрывающий `404` для
  чужой/неизвестной операции, отсутствия полноправности и отсутствия права
  чтения служебной записи. `info` — диагностика:
  для неполноправного сеанса она показывает `writeEnabled:false`/`operations:[]`,
  но не разрешает запись.
- Пароль не передавайте в URL, Git, логи или примеры; `curl` ниже запросит его
  интерактивно. Таймаут клиента не отменяет серверное выполнение; правило
  «не повторять mutating-вызов автоматически» описано в §7.

## 3. Маршруты

Пути относительны `/hs/ai-data-write`, завершающий `/` обязателен.
`{operationId}` — канонический UUID. Query-параметры есть только у metadata
GET; preview/apply/status отклоняют их как `400 invalid_request`. Тело POST —
один JSON-объект; обязателен `Content-Type: application/json` (допускается
`application/json; charset=...`).

| # | Метод | Путь | Назначение |
|---|---|---|---|
| 1 | `GET` | `/ping/` | Доступность, версия, UTC |
| 2 | `GET` | `/info/` | Сборка, `endpoints`, `metadataEndpoints`, admission, лимиты |
| 3 | `POST` | `/v1/operations/preview/` | Допуск и план без записи; `operationId`, `previewToken`, `expiresAt` |
| 4 | `POST` | `/v1/operations/apply/` | Применение сохранённого плана; автоматического повтора нет |
| 5 | `GET` | `/v1/operations/{operationId}/` | Статус, сохранённый результат и аудит |
| 6 | `GET` | `/v1/metadata/objects/` | Список корневых объектов класса |
| 7 | `GET` | `/v1/metadata/description/` | Описание корневого объекта по полному имени |

## 4. `info` и `metadataEndpoints`

`GET /info/` — диагностика без `schemaVersion`. Сокращённый пример
полноправного сеанса (полный ответ также содержит `auth`, `admission`,
`capabilities`, `limits`, `timings` и descriptors `operations`):

```json
{
  "success": true,
  "service": "ai-data-write",
  "version": "0.2.0",
  "specVersion": 1,
  "platformVersion": "8.3.27.2214",
  "endpoints": [
    {"method": "GET", "path": "/ping/", "purpose": "Service availability check"},
    {"method": "GET", "path": "/info/", "purpose": "Service information"},
    {"method": "POST", "path": "/v1/operations/preview/", "purpose": "Preview without writing"},
    {"method": "POST", "path": "/v1/operations/apply/", "purpose": "Apply a previewed operation"},
    {"method": "GET", "path": "/v1/operations/{operationId}/", "purpose": "Operation status and audit"}
  ],
  "metadataEndpoints": [
    {"method": "GET", "path": "/v1/metadata/objects/", "purpose": "Metadata objects of a class"},
    {"method": "GET", "path": "/v1/metadata/description/", "purpose": "Metadata object description"}
  ],
  "writeEnabled": true
}
```

`endpoints` остаётся ровно прежним набором из пяти методов: клиент `write-mcp`
проверяет его состав. Прямой HTTP-клиент схемы метаданных смотрит
`metadataEndpoints`; `write-mcp` пока не предоставляет для них MCP-инструменты.
`metadataEndpoints` объявляются и неполноправному сеансу, но запрос к ним всё
равно проходит admission. `writeEnabled` и `operations` — снимок текущего
сеанса, не глобальный переключатель; `info` не проверяет права на конкретные
цели.

`operations` полноправного сеанса: `constant.set` для
`Константа.ЗаголовокСистемы`, четыре `catalog.element.*` для
`Справочник.ЗначенияСвойствОбъектов` и `object.create` с семействами
`Справочник.*`/`ПланВидовХарактеристик.*`; все `mode:"ordinary"`,
`descriptorVersion:1`, `previewRequired:true`. Target у
`catalog.element.update` в `operations` остаётся совместимым примером для Go,
а не allowlist по имени: прямой HTTP адресует точный справочник из класса
§5.5. Групповых видов (`catalog.group.*`) в `operations` и
`admission.operations` нет: эти массивы остаются совместимым представлением
для Go, sanitizer которого отвергает неизвестные виды. Групповые виды
объявлены отдельно в `directHttp.catalogGroups` (§5.6); серверный допуск
структурный и проверяется на каждом preview/apply. В `limits` —
`previewTokenTtlSeconds:300`, `applyLeaseSeconds:600`,
`operationRetentionSeconds:86400`, `maxResponseBytes:1048576`; значения
соответствуют `AIR_WriteCore`.

`directHttp` — отдельный верхнеуровневый descriptor прямого HTTP (новый
раздел ответа; `write-mcp` его не читает и не требует). Он объявляет
`valueEncoding:"typed-v1"`, матрицу `valueTypes` и правило цели
`constant.set`: точная корневая `Константа.<Имя>` из метаданных подключённой
ИБ, `targetAllowlist:false`, формы `string`/`typed`, явная очистка
`explicit-empty-reference`. Для групп он добавляет `catalogGroups` (§5.6):
семейство видов, структурный класс цели и требования удаления; имена
справочников не перечисляются. `info.operations` остаётся **совместимым
представлением для Go**: его `targets` для `constant.set` —
`["Константа.ЗаголовокСистемы"]` — не ограничивает прямой HTTP и не является
allowlist по имени. Версия 2 для шести операций над справочниками объявляется
только в `directHttp.catalogV2` (§5.8). Новый opt-in создания элемента
точного справочника по метаданным объявляется только в
`directHttp.objectCreate` (§5.9); `descriptorVersion` `object.create`
остаётся `1`, а `info.operations`/`admission.operations` не меняются.
Прямому клиенту следует читать `directHttp`,
а не выводить допустимые цели из `operations`. `directHttp` объявляется и
неполноправному сеансу; это описание сборки, не разрешение записи.

Пример `directHttp` (сокращённо; полный ответ содержит также `constantSet`
формы и `expectedValueForms`):

```json
{
  "schemaVersion": 1,
  "valueEncoding": "typed-v1",
  "valueTypes": [
    {"kind": "string", "tag": "Строка"},
    {"kind": "number", "tag": "Число", "canonical": "decimal-string"},
    {"kind": "boolean", "tag": "Булево"},
    {"kind": "date", "tag": "Дата", "canonical": "YYYY-MM-DD|HH:MM:SS|YYYY-MM-DDTHH:MM:SS"},
    {"kind": "reference", "tagPrefixes": ["СправочникСсылка.<Имя>", "ДокументСсылка.<Имя>", "ПланВидовХарактеристикСсылка.<Имя>"]},
    {"kind": "enum", "tagPrefix": "ПеречислениеСсылка.<Имя>", "value": "metadata value name"}
  ],
  "constantSet": {
    "operationKind": "constant.set",
    "descriptorVersion": 1,
    "targetRule": "exact-root-metadata-name",
    "targetPattern": "Константа.<Имя>",
    "targetAllowlist": false,
    "valueForms": ["string", "typed"],
    "expectedValueForms": ["string", "typed", "unset"],
    "clear": "explicit-empty-reference"
  },
  "catalogGroups": {
    "operationKinds": ["catalog.group.update", "catalog.group.mark_deleted", "catalog.group.delete"],
    "descriptorVersion": 1,
    "targetRule": "exact-catalog-metadata-name",
    "targetClass": {
      "hierarchy": "groups-and-elements",
      "owners": "plans-of-characteristic-types",
      "classMarker": "numeric-element-weight"
    },
    "updateFields": ["Наименование", "Родитель"],
    "previewRequired": true,
    "deleteRequires": []
  },
  "catalogRows": {
    "operationKinds": ["catalog.row.add", "catalog.row.update", "catalog.row.delete"],
    "descriptorVersion": 1,
    "targetRule": "exact-catalog-metadata-name",
    "referenceRule": "exact-catalog-ref-element",
    "tabularSectionRule": "exact-tabular-section-metadata-name",
    "columnsRule": "tabular-section-attributes-only",
    "valueEncoding": "typed-v1",
    "addFields": "provided-partial-platform-defaults",
    "selector": {"rowNumber": "one-based", "match": "and-unique-at-position"},
    "rowCas": "platform-data-version+ordered-section-digest",
    "previewExposesNeighborData": false,
    "previewExposesParentVersion": false,
    "previewRequired": true
  },
  "catalogV2": {
    "descriptorVersion": 2,
    "operationKinds": [
      "catalog.element.update", "catalog.element.mark_deleted", "catalog.element.delete",
      "catalog.group.update", "catalog.group.mark_deleted", "catalog.group.delete"
    ],
    "targetRule": "exact-catalog-metadata-name",
    "stateRule": "present-metadata-and-changed-fields",
    "previewRequired": true,
    "deleteRequires": []
  },
  "objectCreate": {
    "operationKind": "object.create",
    "descriptorVersion": 1,
    "optIn": "parameters.mode: ordinary|load; omission keeps legacy plan/result",
    "targetRule": "exact-catalog-metadata-name",
    "targetExcludes": ["AIR_*", "non-catalog"],
    "targetResultReferenceMaxLength": 256,
    "objectKinds": ["element"],
    "modes": ["ordinary", "load"],
    "fieldsRule": "provided-known-applicable-attributes; unknown rejected",
    "requiredRule": "structural-name-and-subordination; other-fields-optional",
    "fillCheck": "metadata-only; explicit ПроверитьЗаполнение() is not called",
    "standardFields": ["Наименование", "Код", "Родитель", "Владелец"],
    "valueKinds": ["string", "number", "boolean", "date", "reference", "enum"],
    "referenceKinds": ["catalog", "document", "plan-of-characteristic-types", "plan-of-accounts", "plan-of-calculation-types", "exchange-plan"],
    "referenceScope": "catalog, document, plan-of-characteristic-types, plan-of-accounts, plan-of-calculation-types, exchange-plan, enum; other metadata reference types are unsupported",
    "planFormat": "object-create-metadata-v1",
    "planFields": ["format", "mode", "target", "precondition", "changes", "postconditions", "skipped"],
    "skippedRule": "known-optional-unusable-only-with-code-and-reason",
    "previewRequired": true,
    "loadMode": "explicit-only; no automatic switch or retry"
  }
}
```

## 5. Схема метаданных

### 5.1. Список и описание

`GET /v1/metadata/objects/?class=<Класс>`: `class` обязателен и
регистронезависим — `Константа`, `Справочник`, `Документ`. Ответ `200`:
`{success:true, items:[{name, metadataName, synonym}, ...]}`; `items`
отсортирован по `metadataName`, для пустой коллекции — `[]`. Перечисляются все
объекты класса, включая те, для которых запись не поддерживается. Пагинации
нет; слишком большой список — `413 response_limit_exceeded`.

`GET /v1/metadata/description/?metadataName=<ПолноеИмя>`: аргумент — полное имя
**корневого** объекта ровно в форме `Класс.Имя`, без UUID, навигационной
ссылки, пути к реквизиту и представления элемента. Класс и имя сверяются без
учёта регистра; ответ содержит канонические имена из метаданных. Длина 3..256;
ровно две части через точку; имя начинается с буквы, далее буквы, цифры и `_`;
пробелы, дефисы, `/`, второй точки и имя с цифры/`_` — `400 invalid_parameter`.
Неизвестный класс — `400 invalid_parameter`; синтаксически корректное
неизвестное имя того же класса — `404 target_not_found`. `invalid_parameter`
означает невалидный класс, параметр или синтаксис имени, а не отсутствие
корректной цели.

Ответ для константы: `{success:true, object:{name, metadataName, synonym,
class:"Константа", valueType}}`; значение не читается. Для справочника или
документа: `object` содержит `name`, `metadataName`, `synonym`, `class`,
`standardAttributes`, `attributes`, `tabularSections`. Каждая табличная часть
— `{name, synonym, standardAttributes, attributes}`; обе коллекции полей есть
всегда, даже если пусты. Поле — `{name, synonym, type:{types:[...]}}`.
Значения, менеджеры, запросы и строки табличных частей не читаются; схема не
является разрешением записи.

### 5.2. Типы

| `kind` | Поля | Смысл |
|---|---|---|
| `string` | `qualifiers.length` (0 — без ограничения), `qualifiers.allowedLength` (`variable`/`fixed`) | Строка |
| `number` | `qualifiers.digits`, `qualifiers.fractionDigits`, `qualifiers.allowedSign` (`any`/`nonNegative`) | Число |
| `date` | `qualifiers.dateFractions` (`date`/`time`/`dateTime`) | Дата |
| `boolean`, `uuid`, `valueStorage` | — | Булево, UUID, хранилище значения |
| `binary` | `qualifiers.length`, `qualifiers.allowedLength` | Двоичные данные |
| `reference` | `referenceType`, `metadataName` (если найден), `xmlTypeName`, `xmlNamespace` | Ссылка на объект метаданных |
| `definedType` | `xmlTypeName`, `xmlNamespace` | `Characteristic.*`/`DefinedType.*`; не ссылка ПВХ |
| `other` | `xmlTypeName`+`xmlNamespace` либо только `presentation` | Нераспознанный вариант |

`type` — `{types:[...]}` со всеми вариантами `ОписаниеТипов`; квалификаторы
относятся к своему варианту. Для вариантов с XML QName каноничны `xmlTypeName`
и `xmlNamespace`; `referenceType` — компонент QName до точки (`CatalogRef`,
`DocumentRef`, …), а не локализованное представление. `metadataName`
добавляется только если объект найден. Представление типа не обещает принять
его на запись.

### 5.3. Один сценарий curl

`--data-urlencode` кодирует кириллицу (например, `class=Документ` →
`class=%D0%94%D0%BE%D0%BA%D1%83%D0%BC%D0%B5%D0%BD%D1%82`). Пароль `curl`
запросит интерактивно.

```bash
aidw() {
  curl --silent --show-error --user "$AIDW_USER" \
    --header 'Accept: application/json' \
    --write-out '\nHTTP %{http_code}\n' "$@"
}

aidw "$AIDW_BASE/ping/"
aidw "$AIDW_BASE/info/"
aidw --get --data-urlencode 'class=Документ' "$AIDW_BASE/v1/metadata/objects/"
DOC='Документ.ПоступлениеТоваровУслуг'   # возьмите items[].metadataName из списка
aidw --get --data-urlencode "metadataName=$DOC" "$AIDW_BASE/v1/metadata/description/"
aidw --get --data-urlencode 'metadataName=Константа.ЗаголовокСистемы' "$AIDW_BASE/v1/metadata/description/"
aidw --get --data-urlencode 'metadataName=Документ.AIDW_Отсутствующий_Объект' "$AIDW_BASE/v1/metadata/description/"
```

Список возвращает `{success:true, items:[{name, metadataName, synonym}, ...]}`.
Сокращённый успешный ответ описания (реальный ответ содержит все реквизиты и
табличные части):

```json
{
  "success": true,
  "object": {
    "name": "ПоступлениеТоваровУслуг",
    "metadataName": "Документ.ПоступлениеТоваровУслуг",
    "synonym": "<синоним>",
    "class": "Документ",
    "standardAttributes": [
      {"name": "Дата", "synonym": "Дата", "type": {"types": [{"kind": "date", "qualifiers": {"dateFractions": "dateTime"}}]}}
    ],
    "attributes": [
      {"name": "Контрагент", "synonym": "Контрагент", "type": {"types": [{"kind": "reference", "xmlTypeName": "CatalogRef.Контрагенты", "xmlNamespace": "<URI>", "referenceType": "CatalogRef", "metadataName": "Справочник.Контрагенты"}]}}
    ],
    "tabularSections": [
      {
        "name": "Товары",
        "synonym": "<синоним>",
        "standardAttributes": [],
        "attributes": [
          {"name": "Количество", "synonym": "Количество", "type": {"types": [{"kind": "number", "qualifiers": {"digits": 15, "fractionDigits": 3, "allowedSign": "any"}}]}}
        ]
      }
    ]
  }
}
```

Константа возвращает ту же оболочку с `class:"Константа"` и `valueType` без
поля значения. Синтетический ответ на отсутствующее имя:

```json
{
  "success": false,
  "schemaVersion": 1,
  "code": "target_not_found",
  "message": "Цель не найдена.",
  "details": {},
  "correlationId": "corr-metadata-404-01"
}
```

### 5.4. Значения `constant.set` и прямой HTTP

`constant.set` адресуется точной корневой константе по метаданным подключённой
ИБ: `target` — ровно `Константа.<Имя>`, совпадающее с `metadataName`, без
UUID, навигационной ссылки, пути к реквизиту и представления. Имя не
перечисляется в коде и не берётся из `info.operations`; `AIR_*` и
несовпадение полного имени отклоняются. `Константа.ЗаголовокСистемы` —
пример, не единственная цель. Наличие типа в схеме §5 не даёт права записи:
preview и apply проверяют права чтения/изменения цели, права на служебные
записи и права на ссылки.

Матрица типа константы. Поддерживаемые варианты матрицы допускаются, а
неподдержанные варианты составного `valueType` отбрасываются: цель
допускается при хотя бы одном поддерживаемом варианте, `type` может явно
выбрать только поддерживаемый, неподдержанный вход — `400`, непредставимое
текущее значение в preview — `403 operation_not_allowed`; в финальном CAS —
terminal `409 conflict` (см. ниже). Простая строковая
форма — только при `valueType` ровно `Строка`; для составного
`Строка|ПланСчетовСсылка.<Имя>` нужна типизированная `"type":"Строка"`.

| `type` | `value` | Правила |
|---|---|---|
| `Строка` | JSON-строка | `length` и `allowedLength` из §5.2; `fixed` требует точную длину, `variable` — не больше длины; пустая строка — значение, не «отсутствие» |
| `Число` | точная десятичная строка | `-?digits[.digits]`, без экспоненты, `+`, ведущих нулей и пробелов; проверяются `digits`, `fractionDigits`, `allowedSign`; число разбирается без потери точности и сравнивается по канонической десятичной записи |
| `Булево` | `true`/`false` | только JSON-булево; `0`/`1` и строки не принимаются |
| `Дата` | `YYYY-MM-DD`, `HH:MM:SS` или `YYYY-MM-DDTHH:MM:SS` | форма выбирается `dateFractions` (`date`/`time`/`dateTime`); точность — секунда, без часового пояса, `Z`, долей секунды и нормализации несуществующих дат |
| `СправочникСсылка.<Имя>`, `ДокументСсылка.<Имя>`, `ПланВидовХарактеристикСсылка.<Имя>` | канонический UUID | точный тег семейства и имени; на preview и повторно в финальном apply проверяются право чтения и существование объекта; без автосоздания, поиска по представлению и подстановки пустой ссылки |
| `ПеречислениеСсылка.<Имя>` | имя значения перечисления из метаданных | не синоним и не представление; имя сверяется с `ЗначенияПеречисления` |
| `{"type":"<ссылочный тег>","clear":true}` | — | явная очистка ссылочного/перечислимого значения; отдельная форма, не пустая ссылка «по умолчанию» |

UUID ссылки клиент получает в той же ИБ: через `live-mcp`, читающий HTTP этой
ИБ или `result.reference` явно созданного объекта. UUID из другой ИБ,
навигационная ссылка и представление не принимаются; автосоздания и поиска по
представлению нет.

Простая строковая форма сохраняется: `parameters.value` — JSON-строка, а
`expectedValue` — тоже строка. Она допустима, только когда тип цели ровно
`Строка`; для остальных типов и составного типа нужна явная форма. Смешивать
строковую `value` с типизированным `expectedValue` (и наоборот) нельзя.

Типизированная форма значения:

```json
{"type": "Число", "value": "123.45"}
{"type": "Булево", "value": false}
{"type": "Дата", "value": "2026-12-01"}
{"type": "СправочникСсылка.Контрагенты", "value": "11111111-1111-4111-8111-111111111111"}
{"type": "ПеречислениеСсылка.ВидыЦен", "value": "Закупочная"}
{"type": "СправочникСсылка.Контрагенты", "clear": true}
```

Поля значения — только `type` и одно из `value`/`clear`; в `expectedValue` и
снимках дополнительно допустим `set`. `null`, отсутствие `value` без `clear`,
число в JSON-виде (`123.45` вместо строки) и неизвестные поля отклоняются
(`400 invalid_parameter`). Для составного типа `type` явно выбирает вариант;
вариант вне типа цели — `400`, неподдерживаемый тип цели — `403`.

Предусловие `expectedValue` необязательно. Простая форма — строка. В
типизированной форме снимок:

```json
{"set": false}
{"set": true, "type": "Число", "value": "123.45"}
{"set": true, "type": "СправочникСсылка.Контрагенты", "clear": true}
```

`set:false` означает, что `Константа.<Имя>.Получить()` вернула `Неопределено`
(значение не установлено), и не подменяется пустой строкой, нулём или `Ложь`.
`set:true` различает реальный тип и значение. Пустая строка, `0` и `false` —
обычные значения. Пропуск `expectedValue` фиксирует текущий снимок. Сравнение
на preview и в финальном apply: строка — побайтово без trim; число — по
канонической десятичной записи; дата, ссылка и перечисление — по канонической
форме и точному тегу.

Доступность ссылки проверяется на preview и повторно в финальной транзакции.
На preview отсутствующая/недоступная ссылка — `409 conflict`, отсутствие права
чтения — `403 user_not_admitted`; операция не создаётся. В финале исчезнувшая
ссылка даёт terminal `failed`/`409 conflict` (persisted `failed`), а
потерянное право чтения — terminal `failed`/`500 apply_failed` после
подтверждённого rollback; после резервации `403` не выдаётся. Сам объект
ссылки не блокируется: конкурентное удаление после проверки и до commit —
остаточный риск координации писателей.

Сохранённый CAS-снимок (`precondition`) проверяется как сохранённая форма:
typed — без живой схемы/квалификаторов, legacy — как строка. Поэтому legacy
fixed-строка с исходным `Неопределено` (нормализованным в `""` в простой
строковой форме на preview) не отвергается на apply. Если после preview
текущее значение стало вариантом вне матрицы, CAS — terminal
`failed`/`409 conflict`; непредставимое значение после записи — terminal
`failed`/`500 apply_failed`.

`plan` preview для строковой формы не меняется и содержит ровно `mode`,
`target`, `precondition:{expectedValue}`, `changes:{value}`,
`postconditions:{value}`; все значения — строки. Типизированный план добавляет
`"valueEncoding":"typed-v1"`; `precondition.expectedValue` — снимок,
`changes.value` и `postconditions.value` — типизированное значение. Apply
использует сохранённый план как источник значений; сырые строки в отдельных
полях записи операции не разбираются как JSON. Старые незавершённые строковые
планы применяются по прежней семантике, исторические терминальные результаты
читаются без пересчёта.

`result` применённой строковой операции прежний: `{target, previousValue,
value}` — строки; `resultValueHash` — SHA-256 фактически перечитанной строки.
Типизированный `result`: `{target, valueEncoding:"typed-v1", previousValue,
value}` — снимки, `resultValueHash` — SHA-256 канонического JSON снимка
`value`. `audit` в обоих случаях содержит только хеш, а не значения. GET и
точный повтор отдают сохранённый `result`, не перечитывая текущую цель.

Точный повтор **физически сохранённого** терминального `constant.set`
(`applied`/`failed`/`unknown`) и физически `expired` не требует текущей схемы
и прав на цель: после аутентификации, полноправности, проверки владельца,
служебного доступа, токена и ключа для `applied`/`failed`/`unknown`
возвращается сохранённый статус/`result`, для `expired` — `409
preview_expired`. Физически `previewed` требует проверки схемы и прав цели под
резервацией; вычисленный на чтении `expired` не считается терминальным и этих
проверок не отменяет. `in_progress` прав цели не перечитывает: второй мутации
нет. После успешного apply и после любого ответа `409` клиент подтверждает
состояние явным `GET`, который читает сохранённые `status`/`result`/`audit`;
состояние после `409` не обязано быть терминальным.

Ошибки не меняют данные: `403 operation_not_allowed` — цель/тип не поддержан
или операция не разрешена; `400 invalid_parameter` — форма, квалификаторы,
вариант, имя перечисления или UUID неверны; `409 conflict` — ссылка не найдена
либо недоступна, `expectedValue` не совпал; `403 user_not_admitted` — нет прав
на цель, ссылку или служебные записи. Для ссылки отсутствие объекта не
превращается в пустую ссылку. Существование и право чтения проверяются на
preview и в финальной транзакции (см. выше); в финале это terminal `failed`
(`409` для исчезнувшей ссылки, `500 apply_failed` для потерянного права), не
`403`.

Пределы: типизированное значение не расширяет `maxRequestBytes`; входная
строка ограничена `maxStringLength` и квалификатором. Сохранённый CAS-снимок
(`precondition`) проверяется только по форме; записываемое значение
сохранённого плана (`changes`/`postconditions`) — только квалификатором, без
лимита входа; десятичная строка — 64 символами, имя значения перечисления —
128, UUID — 36. Это пределы формы сервиса, не квоты платформы.

### 5.5. `catalog.element.update` для прямого HTTP

`catalog.element.update` адресуется точному `target` — `Справочник.<Имя>` из
метаданных подключённой ИБ. Допуск намеренно узкий и не зависит от имени
примера: справочник обязан иметь иерархию папок и элементов
(`СправочникДопускаетГруппы`), быть подчинённым (владельцы — только планы
видов характеристик) и иметь применимый к элементу числовой реквизит `Вес`.
Произвольные справочники, включая учётные записи и профили доступа, целью
update не являются и получают `403 operation_not_allowed`. Допуск
повторяется в финальной транзакции apply. `reference` —
типизированная ссылка ровно этого справочника, `ЭтоГруппа=false`. Операция
меняет только элемент; `Владелец`, `ЭтоГруппа` и `ПометкаУдаления` не
изменяются.

Фактический владелец элемента не меняется, но проверяется на preview и
повторно в финальном apply по тому же правилу, что
`object.create` и групповые `update`/`mark_deleted`: владелец существует,
соответствует `ИспользованиеПодчинения` цели, не помечен на удаление, для
владельца-ПВХ содержит точный тип ссылки цели в `ТипЗначения` и не делегирует
дополнительные значения. Право чтения владельца проверяется явно. На preview
незаполненный владелец — `409 conflict` до проверки права чтения. Для
заполненной ссылки сначала проверяется право `ПравоДоступа`; его отсутствие —
`403 user_not_admitted`, а исчезнувшая ссылка — `409 conflict` только при
наличии права и штатном результате чтения без объекта; ошибка или ограничение
чтения (RLS) за этот конфликт не выдаётся. Недопустимый владелец при наличии
права — `409 conflict` без создания операции. В финальной транзакции CAS
фиксирует фактического владельца, его строка блокируется по точному type/UUID
из `precondition.state` до повторной проверки (тот же приём, что для группы).
В финале при наличии права незаполненный или недопустимый владелец — terminal
`failed`/`409 conflict` без мутации, исчезнувший — тот же отказ только при
штатном результате чтения без объекта; потерянное право, ошибка или
ограничение чтения (RLS) — terminal `failed`/`500 apply_failed` (как для
родителя). Ранее созданный pending preview с таким владельцем не применяется.
Повторный preview сам по себе не исправляет владельца: он вернёт тот же отказ,
пока владелец не приведён в допустимое состояние.

`fields` — непустой объект; допустимы `Наименование`, `Вес`, `Родитель`:

- `Наименование` — строка в квалификаторе стандартного реквизита цели.
- `Вес` — число; квалификатор берётся из реквизита `Вес` метаданных цели.
- `Родитель` — типизированная ссылка того же справочника; родитель только
  папка, существует, не помечен на удаление и принадлежит тому же владельцу.
  Иерархия элементов и перенос в потомка в этот срез не входят. Несовместимый
  родитель — `409 conflict` на preview без создания операции; в apply проверка
  повторяется под блокировкой и отказ не меняет элемент.

`plan.precondition` содержит `reference` и `state` шести полей:
`Наименование`, `Вес`, `Владелец`, `Родитель`, `ЭтоГруппа:false`,
`ПометкаУдаления:false`. `plan.changes` — только переданные поля. Apply сверяет
`precondition.state` (CAS); непереданные поля сохраняются. `postconditions`
содержит `referenceUnchanged:true`, `ownerUnchanged:true`, `ЭтоГруппа:false`,
`ПометкаУдаления:false`; `parentUnchanged:true` добавляется только когда
родитель не передан.

GET/status читает сохранённый `result` без живой схемы цели: форма `state`,
хеш и `ResultReference` проверяются по сохранённым данным, поэтому
переименование каталога или изменение квалификатора после apply не ломает
чтение приложенной операции. Точный replay apply — не только чтение: до
дедупликации он проходит текущий допуск §5.5 и после переименования каталога
или потери структурной применимости может быть отклонён. Метаданные
используются на preview/apply и в CAS.

```json
{
  "schemaVersion": 1,
  "operationKind": "catalog.element.update",
  "parameters": {
    "target": "Справочник.<Имя>",
    "reference": {"type": "СправочникСсылка.<Имя>", "value": "<UUID элемента>"},
    "fields": {
      "Родитель": {"type": "СправочникСсылка.<Имя>", "value": "<UUID папки>"},
      "Вес": 2.5
    }
  }
}
```

Apply — по стандартному телу §7 (`operationId`, `previewToken`,
`idempotencyKey`), без повторной передачи `target`/`fields`. `result` —
`{target, reference, state}` с фактически перечитанными значениями. GET/status
отдаёт сохранённый результат без живой схемы; точный replay apply до
дедупликации проверяет текущий допуск цели и может быть отклонён после
переименования или потери структурной применимости. `target` в
`info.operations` для этого вида остаётся совместимым примером; прямой HTTP
допускает не произвольный справочник, а только класс выше.

### 5.5.1. `catalog.element.delete` (прямой HTTP)

`catalog.element.delete` адресуется точной цели
`Справочник.ЗначенияСвойствОбъектов` и точной типизированной ссылке
(`reference`) существующего элемента: `ЭтоГруппа=false`. Папка вместо элемента
— `409 conflict`. Допуск, право `Удаление` на цель, preview/apply, транзакция и
идемпотентность сохраняются.

Дополнительных предметных запретов у удаления нет: пометка удаления не
требуется (`state.ПометкаУдаления` может быть `true` или `false`),
предопределённость, наличие детей, входящие ссылки и допустимость владельца не
проверяются. Решение принимает один штатный `Объект.Удалить()` в явном
`Попытка/Исключение`; каскада, отвязок, автопометки и смены режима нет.
**Штатный метод не проверяет целостность и может оставить ссылки** на удалённый
элемент в других таблицах.

`plan.precondition` — ровно `{reference, state}`; `state` — снимок шести полей
`Наименование`, `Вес`, `Владелец`, `Родитель`, `ЭтоГруппа:false`,
`ПометкаУдаления` (любое фактическое значение). `changes`/`postconditions` —
`{exists:false}`. Финальная транзакция блокирует строку операции и точную цель,
требует точную форму `precondition`, сверяет снимок/CAS (включая фактическую
пометку), вызывает `Объект.Удалить()` и подтверждает отсутствие выборкой по
точной ссылке **без фильтра по пометке**; только пустой результат — успех.
Pending CAS удаления сравнивает **фактические поля** сырого снимка: имя
посимвольно, `Вес` численно, флаги равенством, ссылки — каноническими парами
`type`/`value`. Пустое или длинное `Наименование` и `Вес` вне текущих
квалификаторов не перепроверяются бизнес-валидаторами и не превращают
ожидание в ошибку.
`result` — `{target, reference, exists:false}`.

Незавершённый план прежней версии, где `precondition` содержал
`references`/`children`, новым ослабленным правилом не выполняется: apply
возвращает terminal `failed`/`409 conflict`, и требуется новый preview. Уже
применённые старые операции, их GET и точный повтор читают сохранённый
результат и остаются доступными.

Ошибки: `403 operation_not_allowed` — цель не допущена; `404 target_not_found`
— цели нет на preview; `409 conflict` — папка вместо элемента, несовпадение
CAS или план прежней версии без нового preview. Отказ штатного `Удалить()`
(например, ограничение платформы) — terminal `failed`/`500 apply_failed` после
подтверждённого rollback, не успех. Невидимые сеансу ссылки и другой писатель
между проверкой и commit остаются риском; сервис их не устраняет.

### 5.6. Группы: `catalog.group.update`/`mark_deleted`/`delete` (прямой HTTP)

Три групповых вида адресуются точному `target` — `Справочник.<Имя>` из
метаданных подключённой ИБ. Допуск намеренно узкий и структурный: справочник
обязан иметь иерархию папок и элементов (`СправочникДопускаетГруппы`), быть
подчинённым (все владельцы — только планы видов характеристик) и иметь
применимый к элементу числовой реквизит `Вес`. `Вес` остаётся только маркером
класса: у группы он не читается, не пишется и в план/результат не входит.
Имена справочников не перечисляются; `targetClass` в
`directHttp.catalogGroups` описывает класс, а не цель. Допуск повторяется в
финальной транзакции apply. Групповые виды не входят в
`info.operations`/`admission.operations`; их объявляет только
`directHttp.catalogGroups` (совместимость `info` с Go).

Общее для трёх видов:

- `reference` — типизированная ссылка ровно этого справочника
  (`{"type":"СправочникСсылка.<Имя>","value":"<UUID>"}`), существующая
  **группа** (`ЭтоГруппа=true`). Элемент вместо группы — `409 conflict`
  («Цель должна быть папкой»).
- для `update`/`mark_deleted` группа не предопределена, а владелец не меняется
  и обязан быть допустимым: существующий элемент-владелец, не помеченный,
  соответствующий `ИспользованиеПодчинения`, с допустимым типом и (для ПВХ)
  `ТипЗначения`, содержащим тип ссылки цели; делегирование дополнительных
  значений не допускается.
- `catalog.group.delete` не имеет дополнительных предметных запретов: пометка,
  предопределённость, дети, входящие ссылки и допустимость владельца не
  проверяются (§5.6, `catalog.group.delete`).
- все три вида требуют preview и идемпотентный apply по §7. Отказ до apply
  (validation/admission/conflict на preview) не меняет данные; terminal
  `failed` означает подтверждённый rollback, а `unknown` не выдаётся за
  отсутствие изменения.

`catalog.group.update`:

- `parameters`: `target`, `reference`, `fields`; `fields` — непустой объект,
  только `Наименование` и/или `Родитель`; `Вес`, `Владелец`, `ЭтоГруппа` и
  `ПометкаУдаления` не принимаются.
- цель не должна быть помечена на удаление; эта операция пометку не снимает.
- `Наименование` — строка в квалификаторе стандартного реквизита цели.
- `Родитель` — типизированная ссылка того же справочника, непустая; родитель
  только существующая папка, не помеченная, того же владельца; не сама цель и
  не её потомок. Родитель-элемент — `409 conflict` с отличимым сообщением
  «Новый родитель группы должен быть папкой», без изменения. Потомок
  проверяется обходом всей цепочки предков нового родителя на preview и
  повторно в финальной транзакции; перенос в потомка — `409 conflict`
  («Нельзя перенести папку в собственного потомка»), без изменения. Оба текста
  фиксированы в BSL, не содержат данных и не меняют сообщения прежних
  операций; они гарантируются только в preview-конверте. В терминальном
  `failed` применяется общий `code:"conflict"` со стандартным сообщением,
  детальная причина не обещается.
- `plan.precondition` — `{reference, state}`; `state` — снимок пяти полей
  `Наименование`, `Владелец`, `Родитель`, `ЭтоГруппа:true`,
  `ПометкаУдаления:false` (без `Вес`).
- `plan.changes` — только переданные поля; `postconditions` —
  `{referenceUnchanged:true, ownerUnchanged:true, ЭтоГруппа:true,
  ПометкаУдаления:false}`; `parentUnchanged:true` добавляется, только если
  `Родитель` не передан.
- `result` — `{target, reference, state}` с теми же пятью ключами; GET/status
  читает сохранённый результат без живой схемы.
- Финальная транзакция блокирует строку операции, целевую группу, нового
  родителя и цепочку его предков; после захвата блокировок цепочка
  перечитывается и сравнивается, нестабильная цепочка — `409` без записи.
  Табличная блокировка `object.create` на ту же таблицу сериализует
  конкурирующие создания с этими строчными блокировками; межраздельная
  координация не обещается.

```json
{
  "schemaVersion": 1,
  "operationKind": "catalog.group.update",
  "parameters": {
    "target": "Справочник.<Имя>",
    "reference": {"type": "СправочникСсылка.<Имя>", "value": "<UUID группы>"},
    "fields": {
      "Наименование": "<новое имя>",
      "Родитель": {"type": "СправочникСсылка.<Имя>", "value": "<UUID папки>"}
    }
  }
}
```

`catalog.group.mark_deleted`:

- `parameters`: `target`, `reference`.
- цель — группа, не предопределённая, ещё не помеченная, **без подчинённых**:
  0 детей в видимости сеанса. Дети проверяются отдельным прямым запросом по
  `Родитель` (`ВЫБРАТЬ ПЕРВЫЕ 1`, без `РАЗРЕШЕННЫЕ` и без фильтра по пометке);
  на preview и повторно в финальной транзакции под табличной блокировкой
  каталога цели. Входящие ссылки при пометке не проверяются, каскада нет.
- `plan.precondition` — `{reference, state}`; `changes` —
  `{ПометкаУдаления:true}`; `postconditions` — `{ПометкаУдаления:true}`;
  прочие поля `state` должны остаться прежними.
- `result` — `{target, reference, state}` с `ПометкаУдаления:true`.
- Каскада нет: дети не помечаются и не изменяются.

`catalog.group.delete`:

- `parameters`: `target`, `reference`.
- Отдельного требования разделения данных или монопольного режима нет:
  сервис не проверяет и не включает монопольный режим, не меняет разделение
  данных и настройки ИБ.
- Дополнительных предметных запретов нет: пометка удаления не требуется
  (`state.ПометкаУдаления` может быть `true` или `false`), предопределённость,
  дети, входящие ссылки и допустимость владельца не проверяются. Точную группу,
  права и неизменность плана (CAS) проверяет сервис, удаляет один штатный
  `Объект.Удалить()` в явном `Попытка/Исключение`. **Штатный метод не
  проверяет целостность и может оставить ссылки** на удалённую группу и её
  детей в других таблицах; каскада нет.
- `plan.precondition` — ровно `{reference, state}`; `state` — снимок пяти полей
  `Наименование`, `Владелец`, `Родитель`, `ЭтоГруппа:true`,
  `ПометкаУдаления` (любое фактическое значение). `changes`/`postconditions` —
  `{exists:false}`.
- Финальная транзакция берёт **табличную блокировку каталога цели** (строку
  владельца delete не читает и не блокирует), требует точную форму
  `precondition`, сверяет фактические поля сырого снимка (имя посимвольно,
  ссылки — каноническими парами; без бизнес-валидаторов), затем
  `Объект.Удалить()` и подтверждает отсутствие точной
  выборкой по ссылке **без фильтра по пометке**: только пустой результат —
  успех.
- Незавершённый план прежней версии, где `precondition` содержал
  `references`/`children`, новым ослабленным правилом не выполняется: apply
  возвращает terminal `failed`/`409 conflict`, и требуется новый preview. Уже
  применённые старые операции, их GET и точный повтор читают сохранённый
  результат и остаются доступными.
- Без каскада, отвязок и обхода. Табличная блокировка каталога не защищает
  сторонние таблицы. Невидимые сеансу ссылки и другой писатель между проверкой
  и commit не исключаются; остаточный риск принимает вызывающий администратор,
  полного охвата разделов сервис не обещает. `УдалитьОбъекты` не используется.
- `result` — `{target, reference, exists:false}`.

Ошибки: `403 operation_not_allowed` — цель не из структурного класса;
`404 target_not_found` — цель не найдена на preview; `409 conflict` —
элемент вместо группы, недопустимый родитель/перенос в потомка для update,
несовпадение CAS, план удаления прежней версии без нового preview. Для mark
дополнительно остаются предопределённость, пометка и дети. В финальной
транзакции исчезнувшая цель — `failed/conflict`, не `404`. Отказ штатного
`Удалить()` — terminal `failed`/`500 apply_failed` после подтверждённого
rollback, не успех. Отличимые тексты отказов «родитель-элемент»/«перенос в
потомка» гарантируются только на preview; в терминальном `failed` сохраняются
код `conflict` и стандартное сообщение, детальная причина не обещается.

### 5.7. Строки табличных частей: `catalog.row.add`/`update`/`delete` (прямой HTTP)

Три HTTP-only вида адресуют одну строку табличной части существующего элемента
справочника. В `info.operations`/`admission.operations` их нет (совместимость с
Go); объявление — `directHttp.catalogRows` (§4), серверный допуск структурный и
проверяется на каждом preview/apply. Это не пакетная замена ТЧ, не движения
документов и не API чтения.

Общее:

- `target` — точное `Справочник.<Имя>` из метаданных подключённой ИБ, не
  `AIR_*`; у справочника должна быть хотя бы одна ТЧ, применимая к элементу
  (`Использование <> ДляГруппы`). `reference` — типизированная ссылка ровно
  этого справочника на существующий **элемент** (`ЭтоГруппа=false`); папка
  вместо элемента — `409 conflict`. Пометка удаления родителя не является
  условием операции и не меняется; операция её не снимает.
- `tabularSection` — точное имя применимой к элементу ТЧ из метаданных цели;
  ТЧ с `Использование = ДляГруппы` не адресуется. Адресуются только реквизиты
  ТЧ (`attributes`); стандартные поля (например, `НомерСтроки`) и служебные
  имена `AIR_*` в `fields`/`expectedFields` не принимаются. Неизвестная,
  неприменимая или неверная ТЧ/колонка — `400 invalid_parameter`.
- Значения — typed-v1 §5.4: `{"type":"...","value":...}` либо
  `{"type":"<ссылочный тег>","clear":true}` для пустой ссылки/перечисления.
  В `expectedFields` принимается снимок `{set:true,...}` или `{set:false}`
  (неустановленная ячейка); в `fields` допустима только форма значения, поэтому
  явно задать `set:false` нельзя — неустановленное значение сохраняется
  пропуском поля или приходит из штатной инициализации/уже сохранённой строки.
  `null`, `set` в `fields`, неизвестные поля и неподдерживаемые варианты типа —
  `400`; отсутствие права чтения ссылки — `403`. Автосоздания, поиска по
  представлению и подстановки пустой ссылки нет.
- Допуск строк структурный: точный справочник с хотя бы одной применимой к
  элементу ТЧ; конкретная ТЧ и колонки проверяются по схеме. Каждая колонка
  применимых ТЧ должна иметь хотя бы один поддерживаемый typed-v1 вариант, а
  фактические значения — быть представимыми; иначе фактическая форма не
  поддерживается и операция fail-closed — `403 operation_not_allowed` на
  preview, `409 conflict` в финальной транзакции. Неприменимые к элементу ТЧ
  (`ДляГруппы`) не адресуются, не читаются для digest и не проверяются
  до/после. Это ограничение среза, а не свойство платформы. Операция читает
  применимые ТЧ объекта целиком для digest/проверки; постраничного и пакетного
  API нет.
- `add` дописывает строку в конец; `selector` не принимается. `fields` —
  непустой набор переданных колонок; непереданные получают штатную
  инициализацию `Добавить()`. Ожидание для переданных колонок берётся сразу из
  декодированного значения, defaults снимаются только для непереданных, чтобы
  временное `Неопределено` у переданной колонки не мешало записи. После записи
  сверяется полная строка; неустановленная ячейка (`Неопределено`) входит в
  снимок как `{set:false}`.
- `update`/`delete` принимают `selector:{rowNumber,expectedFields}`.
  `rowNumber` — 1-based позиция на момент preview, **не** постоянный
  идентификатор. `expectedFields` — непустой AND-предикат по точным именам
  колонок и typed-v1 ожиданиям (включая `{set:false}`); он ищется по всей ТЧ и
  обязан дать ровно одно совпадение именно на позиции `rowNumber`. Ноль
  совпадений, несколько или другая позиция — `409 conflict` без частичной
  записи и без воздействия на другую строку. `update.fields` — непустое
  подмножество колонок; непереданные колонки, в том числе сохранённое
  `Неопределено`, не меняются. `delete` не принимает `fields` и удаляет только
  одну строку; относительный порядок остальных сохраняется.
- Приватная связь apply с preview: в записи операции сохраняются
  `ВерсияДанных` родителя и компактный ordered digest целевой ТЧ (SHA-256
  массива per-row SHA-256 полных строк). Публичный `plan` этих данных не
  содержит. Финальная транзакция блокирует строку операции и строку родителя,
  повторно читает `ВерсияДанных`, digest и селектор, выполняет одну штатную
  `Записать()` и перечитывает полные строки/порядок целевой ТЧ и digest прочих
  ТЧ. Несовпадение version/digest/selector до записи — rollback и
  `failed`/`conflict`; расхождение полных строк/прочих ТЧ после записи —
  rollback и `failed`/`apply_failed`; частичной записи нет. Обработчики
  `ПередЗаписью`/`ПриЗаписи` и подписки не отключаются: если они меняют
  ожидаемые строки или другие ТЧ, операция не подтверждается. Общая ТЧ не
  заменяется целиком.
- Пустая/нестроковая `ВерсияДанных` — fail closed. На платформе `8.3.27.2214`
  наблюдалась короткая base64-строка, но формат считается непрозрачным и
  сравнивается точно. Блокировка строки родителя сериализует писателей,
  соблюдающих штатную блокировку записи объекта. Другой писатель, не
  соблюдающий её, не исключается: version+digest обнаруживают изменение только
  на момент финального чтения до записи; изменение после этой проверки и до
  commit, а также вне проверяемых ТЧ, не устраняется. Межраздельная
  координация и ссылочная целостность не обещаются.

План preview:

- `mode:"ordinary"`, `valueEncoding:"typed-v1"`, `target`.
- `precondition`: `reference`, `tabularSection`; для `update`/`delete`
  дополнительно `selector` с каноническим `expectedFields`.
- `changes`: `{fields:{...}}` для `add`/`update`; `{exists:false}` для `delete`.
- `postconditions`: `{append:true}` / `{rowNumberUnchanged:true}` /
  `{exists:false}`.
- `plan` не содержит `ВерсияДанных`, per-row hashes и снимков соседних строк.

Результат:

- `add`/`update` — `{target, reference, tabularSection, rowNumber, row}`;
  `row` — фактически перечитанная полная строка (все реквизиты ТЧ) в
  типизированных снимках `{set,type,value/clear}`; неустановленная ячейка —
  `{set:false}`.
- `delete` — `{target, reference, tabularSection, rowNumber, exists:false}`.
- `resultValueHash` — SHA-256 сохранённого `result`; `audit.resultReference` —
  типизированная ссылка родителя. Соседние строки в результат не попадают.
  GET/status читает сохранённый результат без живой схемы цели; точный replay
  apply до дедупликации проходит текущий допуск §5.7 и может быть отклонён
  после переименования/потери применимости.

Пример добавления (синтетический; `<...>` — подстановки):

```json
{
  "schemaVersion": 1,
  "operationKind": "catalog.row.add",
  "parameters": {
    "target": "Справочник.<Имя>",
    "reference": {"type": "СправочникСсылка.<Имя>", "value": "<UUID элемента>"},
    "tabularSection": "<ТЧ>",
    "fields": {
      "<КолонкаСсылка>": {"type": "СправочникСсылка.<Имя>", "value": "<UUID>"},
      "<КолонкаЧисло>": {"type": "Число", "value": "1.5"}
    }
  }
}
```

`update`/`delete` используют тот же `target`/`reference`/`tabularSection` и
селектор; `update` дополнительно передаёт непустые `fields`, `delete` — нет:

```json
{
  "selector": {
    "rowNumber": 2,
    "expectedFields": {
      "<КолонкаСсылка>": {"type": "СправочникСсылка.<Имя>", "value": "<UUID>"}
    }
  }
}
```

Ошибки: `403 operation_not_allowed` — цель/ТЧ/фактическая форма не
поддерживаются; `404 target_not_found` — элемента нет на preview; `400
invalid_parameter` — ТЧ, колонка, значение или форма selector; `409 conflict` —
папка вместо элемента, selector не уникален/не на позиции, несовпадение
`ВерсияДанных`/digest/CAS. В финале несовпадение даёт terminal
`failed`/`conflict`; отказ штатной записи или постусловия после подтверждённого
rollback — terminal `failed`/`500 apply_failed`. Точные тексты не гарантируются,
конверт кода — да. Операции и статусы — §7.

### 5.8. Каталожные операции `descriptorVersion: 2` (только прямой HTTP)

Для `catalog.element.update` / `mark_deleted` / `delete` и
`catalog.group.update` / `mark_deleted` / `delete` передайте числовое
`descriptorVersion: 2` **на верхнем уровне preview**, рядом с
`schemaVersion: 1`. Без поля действуют прежние правила и формы v1
(§5.5–5.6). Любое явно переданное значение, кроме `2`, или `2` для другого вида — отказ,
а не переход на v1. `object.create` без `mode` и `catalog.element.create` не
меняются; opt-in `parameters.mode` описан в §5.9.
Объявление v2 находится только в `info.directHttp.catalogV2`:
`descriptorVersion: 2`, шесть `operationKinds`, `previewRequired: true`,
`deleteRequires: []`. `operations` и `admission.operations` остаются прежними.
Объявление не даёт прав на цель. Для неизвестной или нечисловой версии
ответ — `400 invalid_request`; для поддерживаемой версии `2` с видом не из
этих шести — `403 operation_not_allowed`.

Пример preview переименования плоского элемента (UUID здесь условный):

```json
{
  "schemaVersion": 1,
  "descriptorVersion": 2,
  "operationKind": "catalog.element.update",
  "parameters": {
    "target": "Справочник.ПрофилиКлючевыхОпераций",
    "reference": {
      "type": "СправочникСсылка.ПрофилиКлючевыхОпераций",
      "value": "e1234567-1234-4321-8765-123456789abc"
    },
    "fields": {"Наименование": "AIDW-TASK6-переименован"}
  }
}
```

- Цель — точное имя корневого справочника в метаданных ИБ, не служебный
  `AIR_*` и не другая неподдерживаемая цель. Тип ссылки обязан соответствовать
  `target`, UUID — существующему объекту нужного вида. Группа возможна только
  при иерархии групп и элементов. Для preview и новой мутации apply проверяются
  штатные права; `ordinary` — единственный режим.
- `update` принимает `Наименование` как строку, `Родитель` как пару
  `{type,value}` (только для иерархии) и применимые к виду собственные
  реквизиты в форме `typed-v1` `{type,value}`: строка, число (каноническая
  десятичная строка), булево, точная ссылка на справочник, документ или ПВХ.
  Например, `"Вес":{"type":"Число","value":"2.50"}` допустим только там,
  где метаданные разрешают этот реквизит для данного вида объекта. Смена
  владельца, очистка, служебные поля и ТЧ в этом срезе не допускаются.
  Фактический владелец, если применим, должен оставаться допустимым. Новый
  родитель должен существовать, иметь точный тип и допустимый вид по иерархии,
  того же владельца (если применим), не быть помеченным, самою целью или её
  потомком. Пропущенные поля не изменяются.
- `mark_deleted` — самостоятельная штатная пометка. Это не условие delete.
  Действуют отдельные ограничения пометки, включая ограничения для
  предопределённой или непустой группы; сервис не помечает подчинённые объекты.
- `delete` — один штатный `Объект.Удалить()` по точной ссылке после повторной
  проверки прав, вида и CAS. Дополнительных предметных предпроверок нет:
  пометка, предопределённость, допустимость владельца, дети и входящие ссылки
  не проверяются как условия удаления. Нет автопометки, собственного каскада
  и обхода штатного отказа. Ссылочная целостность не гарантируется.

В preview `plan.precondition` содержит точные `reference` и `state`.
У плоского элемента из примера `state` содержит `Наименование`,
`ЭтоГруппа: false`, `ПометкаУдаления`. `Владелец` и `Родитель` присутствуют
только у справочников с владельцами или иерархией соответственно. Фактически
неопределённое значение `Владелец` или `Родитель` представляется как `null`,
а не как вымышленная ссылка. При update собственные изменяемые реквизиты
попадают в отдельный ключ `Реквизиты` снимка
в форме `typed-v1` с `set: true`. Фактически неустановленный составной
реквизит имеет снимок `{set:false}`, пустая типизированная ссылка —
`clear:true`; обе формы только для снимка, не для команды очистки. `Вес` не является
обязательным полем или маркером класса. В `changes` собственные реквизиты
нормализованы в форме `{type,value}` без `set`. Для пометки и удаления блок
`Реквизиты` в `state` не нужен. Для update `postconditions` подтверждает
неизменность ссылки, а также владельца и пропущенного родителя там, где они
применимы. Финальный apply под транзакцией перечитывает цель и сравнивает
сохранённый снимок (CAS); для update повторно проверяет схему и зависимости. Успех update
и пометки возвращает `{target, reference, state}` с фактическим состоянием;
успех delete — `{target, reference, exists:false}`. `GET` и точный повтор
читают сохранённый итог, не восстанавливая его из текущих данных.

`schemaVersion: 1`, URL и тела apply/status не меняются. Версия сохраняется
вместе с планом: apply, повтор и status не выбирают её заново. Несовместимый
незавершённый план не переводится на другую версию автоматически. Используйте
`operationId` v2 **только через прямой HTTP**, в том числе для status и повтора:
Go/MCP не поддерживает чтение этих ID. При неопределённом исходе сначала
запросите status и независимо прочитайте цель, не повторяйте мутацию автоматически.

### 5.9. Создание элемента справочника по метаданным (`object.create`, `mode`)

`object.create` сохраняет прежнюю форму без `mode`. Явный
`parameters.mode: "ordinary"|"load"` — opt-in только для
`objectKind:"element"` точного корневого `Справочник.<Имя>`; в этом opt-in
группа, ПВХ, несуществующая цель и `AIR_*` получают отказ. Отсутствие `mode` оставляет
прежние проверки, план/результат, apply и Go/MCP; `descriptorVersion`
`object.create` остаётся `1`, объявление — только
`info.directHttp.objectCreate`.

```json
{
  "schemaVersion": 1,
  "operationKind": "object.create",
  "parameters": {
    "target": "Справочник.<Имя>",
    "objectKind": "element",
    "mode": "ordinary",
    "fields": {
      "Наименование": "<наименование>",
      "Владелец": {
        "type": "СправочникСсылка.<Имя>",
        "value": "<UUID владельца>"
      },
      "Дата": "2026-12-04",
      "ВидОперации": {
        "type": "ПеречислениеСсылка.<Имя>",
        "value": "<ИмяЗначения>"
      },
      "Сумма": 123.45
    }
  }
}
```

- `fields` — объект «имя реквизита метаданных → значение». Unknown,
  табличные части, системные/предопределённые/служебные поля и `AIR_*`
  отвергаются. Пустой `fields` допустим только когда у цели нет структурно
  обязательных применимых полей.
- `Наименование`/`Код` — строки/числа по квалификаторам; `Код` при
  `Автонумерация` можно не передавать, явно пустой код не принимается (поле
  пропускается, платформа может сгенерировать код или отказать). `Родитель` и
  `Владелец` — точные `{type,value}`; владелец проверяется по `Владельцы` и
  `ИспользованиеПодчинения`, фактический `ЭтоГруппа` учитывается и у ПВХ;
  документ — не стандартное семейство владельцев, но допустим, если объявлен
  в `Владельцы`, и группой не считается. `ТипЗначения` и прикладное
  делегирование (`ВладелецДополнительныхЗначений` и т. п.) не проверяются:
  это обычные объявленные реквизиты, а не правило подчинения.
- Собственные реквизиты: скаляр только при фактическом составе типа из одного
  типа, каноническая строка даты, точное имя перечисления либо
  `{type,value}`; составной тип (включая неподдержанный sibling) требует
  `{type,value}` с фактически допустимым вариантом. В scalar-форме
  `number` — JSON-число, в `{"type":"Число","value":...}` — точная десятичная
  строка `typed-v1`; формы не взаимозаменяемы. Дата/перечисление разбираются
  по метаданным, а не по имени цели.
- Обязательность структурная: непустое `Наименование` (если стандартное
  наименование используется) и существующий пригодный `Владелец` для
  подчинённого справочника. `ПроверкаЗаполнения = ВыдаватьОшибку` не делает
  реквизит обязательным для preview или apply; `Код`, `Родитель` и остальные
  реквизиты необязательны. Отсутствие/непригодность структурно обязательного
  поля — отказ до записи. Известное необязательное непригодное **локальное**
  значение не применяется и явно попадает в `plan.skipped` (только
  `invalid_parameter`); права, допуск, `target_not_found`,
  `operation_not_allowed` и внутренние ошибки пропуском не маскируются.
  Неприменимое структурное поле отвергается, а не пропускается. Поддержаны
  `СправочникСсылка`, `ДокументСсылка`,
  `ПланВидовХарактеристикСсылка`, `ПланСчетовСсылка`,
  `ПланВидовРасчетаСсылка`, `ПланОбменаСсылка` и `ПеречислениеСсылка`;
  бизнес-процессы, задачи и другие ссылочные типы платформы в этот срез не
  входят (необязательное поле — skip с причиной, структурно обязательный
  `Владелец` — отказ).
  Универсальность не обещается. Планы счетов/видов расчета/обмена как
  стандартный владелец считаются элементами.
- Legacy-счётный предел 64 поля к opt-in не применяется; действует общий
  `maxRequestBytes`.

План неизменяем, содержит маркер `format:"object-create-metadata-v1"`, `mode`
и точные `{type,value}` в `changes`:

```json
{
  "format": "object-create-metadata-v1",
  "mode": "ordinary",
  "target": "Справочник.<Имя>",
  "precondition": {
    "objectKind": "element"
  },
  "changes": {
    "Наименование": {"type": "Строка", "value": "<наименование>"},
    "Владелец": {"type": "СправочникСсылка.<Имя>", "value": "<UUID>"}
  },
  "postconditions": {
    "objectKind": "element",
    "referenceReturned": true
  },
  "skipped": [
    {"field": "Код", "code": "invalid_parameter", "reason": "Значение не соответствует типу или квалификаторам поля."}
  ]
}
```

`precondition` не дублирует `required`, а `postconditions` — принятый набор
`changes`: apply пересчитывает обязательность и применимость по живой схеме.
`skipped` — информационный список preview, apply его не перепроверяет.
`result` остаётся прежним `{target, reference, objectKind}`. В финальной
транзакции apply разбирает сохранённый план один раз, повторно проверяет
допуск/права/применимость/обязательность, но не меняет принятый тип,
значение или набор, не пропускает
поля и не переключает режим. Несовместимость — только drift, затрагивающий
принятые поля или обязательность (поле исчезло/стало неприменимым или
неподдержанным, ссылка больше не разрешается, появилось новое структурно
обязательное поле); это terminal `failed`/`409 conflict`, а не подстановка
значения.
Проверка применимости, типов и структурных требований обязательна в обеих
ветках; явная `ПроверитьЗаполнение()` сервисом не вызывается; платформа
может применить собственные проверки при записи. `ordinary` пишет без флага
загрузки, `load` — с явным
`ОбменДанными.Загрузка = Истина`; после одной штатной записи принятые поля
перечитываются и сравниваются с `changes`. Платформа может отказать и после
этой проверки — terminal `failed`/`500 apply_failed`.

Структурированный отказ прав/допуска в финале opt-in после подтверждённого
rollback сохраняет `user_not_admitted`/`operation_not_allowed` и
`failed`/`403`; это ограничено только сохранённым планом metadata-v1, legacy
остаётся `apply_failed`/`500`. Утверждение source-level, отдельного
native-прогона этого среза нет. Прочие request-level `403` — отказ запроса.
Ошибка `ordinary` не переключает режим: новый explicit preview в `load` —
отдельное решение администратора после подтверждённого отказа и отката, не
после неясного исхода, отказа прав или инфраструктурной ошибки. Сервис не
вставляет подсказку в ответ; порядок — status и независимое чтение, без
автоматического повтора. Go/MCP этот opt-in не отправляет.

Имя метаданных платформы допускает до 80 символов, поэтому для opt-in
`ResultReference` расширен до 256; новый предел применяется только к
opt-in-цели и чтению её результата. Прежние значения, admission других видов
и каталожных операций v2 не меняются. Изменение включено в поставляемый CFE; при обновлении
ранней версии проверьте необходимость реструктуризации и выполните
проверку и применение CFE в согласованной ИБ.

## 6. Конверты и ошибки

| Где | Успех | Ошибка |
|---|---|---|
| `ping`, `info` | Диагностический JSON без `schemaVersion` | `{success:false, service, code, message, details:{errorClass}}`; без `correlationId` |
| metadata | `{success:true, items:[...]}` или `{success:true, object:{...}}`; без `schemaVersion` и `correlationId` | Конверт отказа: `success:false, schemaVersion:1, code, message, details, correlationId` |
| preview / apply до принятия / status — отказ | — | Конверт отказа; `operationId` — только у apply, если операция уже известна |
| apply после принятия / status | Конверт операции `{success, schemaVersion, operationId, operationKind, descriptorVersion, status, final, mutation, createdAt, updatedAt, previewExpiresAt, correlationId, result, error, audit}`; у apply есть `deduplicated` | `failed`/`unknown` — тоже конверт операции; HTTP 500 без тела после принятия apply — недостоверный ответ, нужен GET |

`X-Correlation-Id` — 1..128 символов `[A-Za-z0-9._:-]`; без него генерируется
UUID. Metadata-успех correlation не возвращает, ошибка возвращает. Основные
коды: `400 invalid_request`/`invalid_parameter`, `401 unauthenticated`,
`403 user_not_admitted`/`operation_not_allowed`, `404 target_not_found`/
`unknown_operation`, `409 conflict`/`preview_expired`/`preview_mismatch`/
`idempotency_conflict`, `413 request_too_large`/`response_limit_exceeded`,
`500 apply_failed`/`outcome_unknown`/`internal_error`. На demo подтверждён `403 operation_not_allowed`; отдельный
`403 user_not_admitted` не проверялся.

## 7. Preview → apply → status

1. **Preview.** `POST /v1/operations/preview/` с `schemaVersion:1`,
   `operationKind`, `parameters`. Для `constant.set` — `target`, `value` и
   необязательный `expectedValue`; `value` — простая строка для строковой
   константы либо типизированный объект §5.4. Для element-операций —
   `fields`/`reference`; для `object.create` — `objectKind`, `fields` и
   необязательный `mode`; для
   групповых видов — `reference` и (только update) `fields` §5.6; для
   `catalog.row.*` — `reference`, `tabularSection`, `fields` и/или `selector`
   §5.7. Ответ
   `200` содержит `operationId`, `previewToken`, `expiresAt`, `correlationId`
   и неизменяемый `plan`. Данные не меняются; `previewToken` действует 300
   секунд. Для типизированного `constant.set` план содержит
   `valueEncoding:"typed-v1"`; для строкового он остаётся прежним.
2. **Apply.** `POST /v1/operations/apply/` с `schemaVersion:1`, `operationId`,
   `previewToken`, `idempotencyKey`. `operationKind`/`parameters`/`target` не
   передаются: используется сохранённый план и его `descriptorVersion`.
   Для `constant.set` и каталожных операций v2 схема и права цели новой
   мутации проверяются в транзакции резервации после token/key/TTL и до
   привязки ключа. Для типизированной константы ссылки и `expectedValue`
   проверяются на preview и в финале (§5.4); для v2 в финальной транзакции
   повторяются допуск, права и CAS (§5.8). Для остальных операций проверка
   допуска и прав цели на входе apply происходит до резервации. Для
   `catalog.row.*` до резервации проверяются только допуск и права цели;
   `ВерсияДанных`, digest и selector читаются в финальной транзакции, поэтому
   CAS-конфликт сохраняется как `failed`/`409`, а не как отказ резервации.
   Точный
   повтор терминального исхода для константы и каталожных операций v2 не
   перечитывает живую схему цели (§5.4, §5.8).
   Apply не повторяется автоматически; точный
   повтор с теми же ID/токеном/ключом не создаёт второй мутации и для
   терминального исхода возвращает `deduplicated:true`. Повтор в `in_progress`
   — `409` с `Retry-After`; другой ключ — `409 idempotency_conflict`.
   `failed` — подтверждённый rollback, `unknown` — исход не подтверждён, это не
   откат и не успех.
3. **Status.** `GET /v1/operations/{operationId}/` без тела; `200` для известной
   операции, сохранённый `result`/`audit` (строковый или типизированный §5.4),
   без чтения текущего состояния цели;
   `404 unknown_operation` для чужой/неизвестной/очищенной. После успешного
   apply и после любого ответа `409` явный GET показывает сохранённое
   состояние операции — не обязательно терминальное (`previewed`/`in_progress`
   возможны). Persisted `409 conflict` после подтверждённого rollback даёт
   `failed`; это отдельный случай, а не свойство любого `409`. Статусы:
   `previewed`/`in_progress` — не финальные, `applied` — `committed`,
   `failed` — подтверждённый rollback, `expired` — apply не принят, `unknown` —
   не подтверждён. Запись операции хранится не менее 86400 секунд; это нижняя
   граница, а не таймер автоочистки: освобождение ключа и `404` по одному
   времени не гарантируются. После `in_progress` дольше 600 секунд GET отдаёт
   `unknown` без новой мутации.

`previewToken` есть в успешном ответе preview; `idempotencyKey` — в
apply-запросе (там же `previewToken`). Бизнес-значения могут быть в
`parameters` preview-запроса, `plan` preview-ответа (`precondition`/`changes`)
и `result` apply/status. Не логируйте и не публикуйте эти тела; защищайте
канал и хранилище. `audit` сам не содержит строк, токена и ключа —
ограничение относится к перечисленным телам.

Если ответ apply потерян или недостоверен (timeout, обрыв, HTML/502,
невалидный JSON), не объявляйте rollback/успех и не повторяйте apply: сначала
GET по известному `operationId` до терминального статуса. Новый preview не
создавайте, пока не подтверждены `failed`/`expired`; для `applied` он не нужен,
для `unknown` — только после независимой проверки оператором. Автоматической
очистки записей в срезе нет; не удаляйте их для восстановления. Прямой HTTP не
имеет клиентского предохранителя `WRITE_MCP_FOR_1C_ENABLE_APPLY` — он относится
только к `write-mcp`; серверный admission обязателен всегда. Операции и
точные формы см. в разделах об отдельных операциях этого справочника.

## 8. Ограничения и риски

- **Обычная запись.** Режим загрузки поддержан только явным opt-in
  `object.create` с `mode:"load"` (§5.9); для остальных операций он не
  поддерживается. `load` не отключает подписки и обработчики БСП/БИТ сам по
  себе: бизнес-последствия и отсутствие других писателей согласует оператор.
  Удаление элемента и группы не включает монопольный режим
  и не гарантирует полный охват разделов: остаточный риск видимости сеанса и
  другого писателя остаётся за оператором. Нативно удаление подтверждено на
  двух собственных непомеченных целях без предварительной пометки и с
  независимым чтением без фильтра по пометке; предопределённые цели, цели с
  входящими ссылками/детьми и исключение `Объект.Удалить()` не
  провоцировались, ссылочная целостность не гарантируется.
- **Строки ТЧ: границы проверки.** На предыдущем CFE подтверждён один
  прямой HTTP-цикл добавления, изменения и удаления строки: preview, точный
  повтор, отказ 409 при устаревшем плане, статус/аудит и независимое чтение.
  На текущем CFE подтверждено добавление двух строк `бит_СтатьиОборотов` в
  новый договор с независимой сверкой; изменение, удаление и повтор добавления
  в этом прогоне не выполнены. Срез
  поддерживает только реквизиты ТЧ, представимые typed-v1, и не является
  пакетной заменой ТЧ, API чтения или реализацией табличных частей документов.
  Обработчики и подписки активны: если они меняют ожидаемые строки, операция
  отклоняется. Конкурентный писатель, не соблюдающий блокировку, не исключён;
  остаточный риск принимает оператор. Номер строки — позиция на момент
  preview, а не постоянный идентификатор.
- **Схема не право.** Metadata GET не разрешает запись и не перечисляет
  изменяемые поля; лимит ответа 1 MiB — форма, не квота платформы.
  `platformVersion`/`compatibilityMode` — диагностика, не доказательство
  совместимости с целевой ИБ.
- **Граница нативной проверки типизации.** На demo-ИБ не нашлось констант
  со ссылками на документы или ПВХ. Для составной константы `Булево|Строка`
  проверен выбор допустимого варианта на preview, но не запись. Недоступный
  по указанному типу UUID отклонён на preview; потеря доступности ссылки
  между preview и apply отдельно не воспроизводилась. Штатные обработчики
  и подписки БСП/БИТ продолжают работать.

## 9. Ссылки

- [Руководство для разработчика 1С](1C-DEVELOPER-GUIDE.md).
- [Договоры из PHP](PHP-CLIENT-GUIDE.md) и [договоры из Python](PYTHON-CLIENT-GUIDE.md).
- [Описание поставки](../../README.md).
