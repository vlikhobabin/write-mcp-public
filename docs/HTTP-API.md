# Прямой HTTP API `AIDataWrite`

Справочник по маршрутам, допуску, типам и жизненному циклу HTTP-операций.

- Собранное расширение: [GitHub Release v0.6.1](https://github.com/vlikhobabin/write-mcp-public/releases/tag/v0.6.1).
- Установка и права: [руководство 1С](1C-DEVELOPER-GUIDE.md).
- Исходники маршрутов: [`src/HTTPServices/AIR_DataWrite.xml`](../extensions/http-write/src/HTTPServices/AIR_DataWrite.xml),
  [`Ext/Module.bsl`](../extensions/http-write/src/HTTPServices/AIR_DataWrite/Ext/Module.bsl).
- Схема метаданных: [`AIR_WriteMetadata`](../extensions/http-write/src/CommonModules/AIR_WriteMetadata/Ext/Module.bsl);
  допуск: [`AIR_WriteAdmission`](../extensions/http-write/src/CommonModules/AIR_WriteAdmission/Ext/Module.bsl).

## 1. Границы

Сервис предоставляет девять HTTP-методов: диагностику, схему метаданных,
preview/apply/status и снимки документа и элемента справочника для редактирования.
Возможности текущей сборки и границы проверок — в [руководстве 1С](1C-DEVELOPER-GUIDE.md).
Примеры синтетические.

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
- Нужен `Use` на конкретный метод. В сборках с операторским допуском его даёт как
  транспортная [`AIR_HTTPWrite`](../extensions/http-write/src/Roles/AIR_HTTPWrite/Ext/Rights.xml), так
  и операторская `AIR_WriteOperator`. Ни одна не даёт прямых прав на данные.
- Для metadata GET, GET снимка и preview/apply проверяются именованный
  HTTP-пользователь в обычном контексте и явно назначенная `AIR_WriteOperator`.
  `Use`, `ПолныеПрава`, `Администрирование` и привилегированный вход не
  заменяют роль. Нет допуска — `403 user_not_admitted`, если запрос дошёл до
  BSL. Обновлённый клиент понимает новый `extension_operator_role` и прежний
  `bsp_full_rights` опубликованного v0.5.0; это строго разные режимы, а не
  запасные способы серверного допуска.
- Preview/apply и точные снимки читают необходимые данные в делегированном
  контексте, а схемы метаданных — без повышения прав. Права и RLS пользователя
  не ограничивают делегированную операцию, но её структурные проверки,
  предпосылки и защищённое хранение остаются обязательными. Preview и точные
  снимки могут вернуть значения цели, напрямую недоступные пользователю.
  GET статуса возвращает владельцу только квитанцию конкретной операции.
  Если запись не найдена или владелец не подтверждён, ответом служит
  `404 unknown_operation`. Сбой повторного чтения у подтверждённого владельца
  описан в §7. `info` — диагностика: если допуск или
  выполнение не подтверждены, `writeEnabled:false`/`operations:[]`.
- Пароль не передавайте в URL, Git, логи или примеры; `curl` ниже запросит его
  интерактивно. Таймаут клиента не отменяет серверное выполнение; правило
  «не повторять mutating-вызов автоматически» описано в §7.

## 3. Маршруты

Пути относительны `/hs/ai-data-write`, завершающий `/` обязателен.
`{operationId}` — канонический UUID. Query-параметры есть у metadata GET и
GET снимка; preview/apply/status отклоняют их как `400 invalid_request`. Тело POST —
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
| 8 | `GET` | `/v1/edit/document/` | Снимок точного документа для `document.update`, шапка или страница ТЧ |
| 9 | `GET` | `/v1/edit/catalog-element/` | Снимок точного элемента справочника для `catalog.element.edit`, шапка или страница ТЧ |

## 4. `info` и `metadataEndpoints`

`GET /info/` — диагностика без `schemaVersion`. Сокращённый пример
допущенного сеанса (полный ответ также содержит `auth`, `admission`,
`capabilities`, `limits`, `timings` и descriptors `operations`):

```json
{
  "success": true,
  "service": "ai-data-write",
  "version": "<версия активной сборки>",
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
  "documentEditEndpoint": {"method": "GET", "path": "/v1/edit/document/", "purpose": "Exact document edit snapshot"},
  "catalogElementEditEndpoint": {"method": "GET", "path": "/v1/edit/catalog-element/", "purpose": "Exact catalog element edit snapshot"},
  "writeEnabled": true
}
```

`endpoints` сохраняет прежний набор из пяти методов. Два GET схемы метаданных
объявлены отдельно в `metadataEndpoints`.
Снимки документа и элемента справочника объявлены отдельно в
`documentEditEndpoint` и `catalogElementEditEndpoint` соответственно;
оба доступны только в прямом HTTP.
`metadataEndpoints` объявляются и недопущенному сеансу, но запрос к ним всё
равно проходит admission. `writeEnabled` и `operations` — снимок текущего
сеанса, не глобальный переключатель; `info` не проверяет права на конкретные
цели.

`operations` допущенного сеанса: `constant.set` для
`Константа.ЗаголовокСистемы`, четыре `catalog.element.*` для
`Справочник.ЗначенияСвойствОбъектов` и `object.create` с семействами
`Справочник.*`/`ПланВидовХарактеристик.*`; все `mode:"ordinary"`,
`descriptorVersion:1`, `previewRequired:true`. Target у
`catalog.element.update` в `operations` — совместимый пример, а не allowlist
по имени: прямой HTTP адресует точный справочник из класса §5.5.
Групповых видов (`catalog.group.*`) в `operations` и `admission.operations`
нет.
Групповые виды
объявлены отдельно в `directHttp.catalogGroups` (§5.6); серверный допуск
структурный и проверяется на каждом preview/apply. В `limits` —
`previewTokenTtlSeconds:300`, `applyLeaseSeconds:600`,
`operationRetentionSeconds:86400`, `maxResponseBytes:1048576`; значения
соответствуют `AIR_WriteCore`.

`directHttp` — отдельный верхнеуровневый дескриптор прямого HTTP.
Он объявляет `valueEncoding:"typed-v1"`, матрицу `valueTypes` и правило цели
`constant.set`: точная корневая `Константа.<Имя>` из метаданных подключённой
ИБ, `targetAllowlist:false`, формы `string`/`typed`, явная очистка
`explicit-empty-reference`. Для групп он добавляет `catalogGroups` (§5.6):
семейство видов, структурный класс цели и требования удаления; имена
справочников не перечисляются. `info.operations` остаётся **совместимым
сокращённым представлением**: его `targets` для `constant.set` —
`["Константа.ЗаголовокСистемы"]` — не ограничивает прямой HTTP и не является
allowlist по имени. Версия 2 для шести операций над справочниками объявляется
только в `directHttp.catalogV2` (§5.8). Новый opt-in создания элемента
точного справочника по метаданным объявляется только в
`directHttp.objectCreate` (§5.9); `descriptorVersion` `object.create`
остаётся `1`, а `info.operations`/`admission.operations` не меняются.
Записи независимого регистра сведений (непериодического или периодического)
объявляются только в
`directHttp.informationRegisterRecords` (§5.10): три вида, полный
типизированный ключ, отдельные `fields` и структурная цель по метаданным.
Эти виды также не входят в `info.operations`/`admission.operations`.
Ограниченный набор записей того же класса объявляется отдельно в
`directHttp.informationRegisterSets` (§5.11): `append`/`replace` по явному
непустому основному отбору, полные ключи и полная карта области. Эти виды
также не входят в `info.operations`/`admission.operations`.
Движения одного регистратора в регистре накопления объявляются отдельно в
`directHttp.accumulationRegisterSets` (§5.13): `append`/`replace` по точной
ссылке регистратора, обязательный `expectedRecords` с фактическими
`lineNumber`, явный `ВидДвижения` для остатков и полная карта области. Эти
виды также не входят в `info.operations`/`admission.operations`.
Документы (`document-v1`) объявляются только в `directHttp.documents`
(§5.12): `create`/`update`/`mark_deleted`/`delete` по точному
`Документ.<Имя>` и ссылке, обычная запись, шапка и несколько ТЧ. Эти виды
также не входят в `info.operations`/`admission.operations`. Обычное изменение
проведённого документа допускается и сохраняет `Проведен`, не проводя и не
отменяя проведение; `mark_deleted`/`delete` проведённого документа
отклоняются, потому что платформенная пометка отменяет проведение, а
удаление может убрать движения. Для отдельного проведения или перепроведения
по ссылке см. `directHttp.documentPost` (§5.12.2).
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
    {"kind": "enum", "tagPrefix": "ПеречислениеСсылка.<Имя>", "value": "metadata value name"},
    {"kind": "movementKind", "tag": "ВидДвиженияНакопления", "values": ["Приход", "Расход"]}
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
  },
  "informationRegisterRecords": {
    "operationKinds": [
      "information_register.record.create",
      "information_register.record.update",
      "information_register.record.delete"
    ],
    "descriptorVersion": 1,
    "targetRule": "exact-information-register-metadata-name",
    "targetExcludes": ["AIR_*"],
    "writeMode": "independent",
    "periodicity": "nonperiodic|withinSecond|withinDay|withinMonth|withinQuarter|withinYear",
    "keyRule": "all-dimensions-and-period-exact-typed-v1",
    "periodRule": "nonempty-dateTime-start-of-unit;second-identity",
    "fieldsRule": "create-all-fields-explicit; update-provided-partial; delete-none",
    "valueEncoding": "typed-v1",
    "createRequires": "key-absent",
    "updateRequires": "key-present-full-record-cas",
    "deleteRequires": "key-present-full-record-cas",
    "recordCas": "full-resources-and-attributes-snapshot",
    "lock": "managed:explicit-exclusive-all-key;automatic:parameterized-for-update-existing-row",
    "actualKeyCheck": "bounded-first-2-exact-typed",
    "dimensionEmptyRule": "platform-valueisfilled-when-metadata-denies-incomplete",
    "planDrift": "conflict-409-before-write;apply-failed-after",
    "planFields": "format,mode,valueEncoding,target,periodicity,key,precondition,changes,postconditions",
    "planFormat": "information-register-record-v1",
    "previewRequired": true,
    "mode": "ordinary",
    "modeRule": "required-exact-ordinary",
    "rights": "read+update"
  },
  "informationRegisterSets": {
    "operationKinds": [
      "information_register.set.append",
      "information_register.set.replace"
    ],
    "descriptorVersion": 1,
    "targetRule": "exact-information-register-metadata-name",
    "targetExcludes": ["AIR_*"],
    "writeMode": "independent",
    "periodicity": "nonperiodic|withinSecond|withinDay|withinMonth|withinQuarter|withinYear",
    "filterRule": "explicit-nonempty-subset-of-metadata-main-filter;equality-only;typed-v1",
    "filterNames": "exact-metadata-names;metadata-order",
    "filterFieldsSource": "dimension.ОсновнойОтбор=true;period when register.ОсновнойОтборПоПериоду=true",
    "recordsRule": "append 1..max; replace 0..max; full keys; all resources and attributes; keys match filter; no duplicate keys",
    "keyRule": "all-dimensions-and-period-exact-typed-v1",
    "valueEncoding": "typed-v1",
    "appendRequires": "keys-absent",
    "replaceRequires": "preview-whole-area-cas",
    "areaCas": "full-bounded-typed-map-of-all-resources-and-attributes",
    "areaRead": "parameterized-top-max+1-whole-projection-no-allowed-select",
    "maxRecords": 100,
    "lock": "managed:exclusive-all-filter-fields;automatic:bounded-top-max+1-whole-projection-for-update",
    "isolation": "managed-exclusive-area;file-auto-table-locks-serializable;client-server-auto-db-dependent-no-phantom-proof",
    "filterApply": "native-instantiate-set-verify-before-first-area-read;repeat-at-apply",
    "planFields": "format,mode,valueEncoding,target,periodicity,filter,filterFields,precondition,changes,postconditions",
    "planFormat": "information-register-set-v1",
    "resultFields": "target,filter,count,records",
    "previewRequired": true,
    "mode": "ordinary",
    "modeRule": "required-exact-ordinary",
    "rights": "read+update",
    "nativeRead": "bounded-query-is-authority;record-set-read-not-used"
  },
  "accumulationRegisterSets": {
    "operationKinds": [
      "accumulation_register.set.append",
      "accumulation_register.set.replace"
    ],
    "descriptorVersion": 1,
    "targetRule": "exact-accumulation-register-metadata-name",
    "targetExcludes": ["AIR_*"],
    "registerKinds": ["turnovers", "balances"],
    "registrarRule": "exact-document-ref-from-registrar-types",
    "filterRule": "exact-registrar-equality;no-other-business-filters",
    "filterFields": ["Регистратор"],
    "recordsRule": "append 1..max; replace 0..max; full fields; lineNumber read-only actual; no registrar in rows",
    "expectedRecordsRule": "mandatory-full-area-snapshot-with-actual-lineNumber;[]-for-empty",
    "valueEncoding": "typed-v1",
    "movementKindRule": "balances:explicit-typed-ВидДвиженияНакопления-Приход|Расход;turnovers:absent",
    "areaCas": "full-bounded-typed-map-with-lineNumber+registrarState",
    "areaRead": "parameterized-top-max+1-whole-projection-no-allowed-select",
    "maxRecords": 100,
    "lock": "managed:exclusive-registrar-area;automatic:bounded-top-max+1-whole-projection-for-update",
    "isolation": "managed-exclusive-area;file-auto-table-locks-serializable;client-server-auto-db-dependent-no-phantom-proof",
    "filterApply": "native-instantiate-set-verify-before-first-area-read;repeat-at-apply",
    "planFormat": "accumulation-register-set-v1",
    "planFields": "format,mode,valueEncoding,target,registerKind,registrar,schema,filter,filterFields,precondition,requested,changes,postconditions",
    "resultFields": "target,registerKind,registrar,count,records",
    "postRead": "area+registrar-state-before-commit",
    "writeCall": "one-set-write-false/true;no-document-write",
    "previewRequired": true,
    "mode": "ordinary",
    "modeRule": "required-exact-ordinary",
    "rights": "read+update-register;read-registrar",
    "nativeRead": "bounded-query-is-authority;record-set-read-not-used"
  }
}
```

## 5. Схема метаданных

### 5.1. Список и описание

`GET /v1/metadata/objects/?class=<Класс>`: `class` обязателен и
регистронезависим. Допустимы ровно 12 классов из таблицы ниже. Ответ `200`:
`{success:true, items:[{name, metadataName, synonym}, ...]}`; `items`
отсортирован по `metadataName`, для пустой коллекции — `[]`. Перечисляются все
объекты класса, включая те, для которых запись не поддерживается. Пагинации
нет; слишком большой список — `413 response_limit_exceeded`.

`GET /v1/metadata/description/?metadataName=<ПолноеИмя>`: аргумент — полное имя
**корневого** объекта ровно в форме `Класс.Имя`, без UUID, навигационной
ссылки, пути к реквизиту и представления элемента. Класс и имя сверяются без
учёта регистра; ответ содержит канонические имена из метаданных. Длина 3..256;
ровно две части через точку; имя начинается с буквы, далее буквы, цифры `0–9` и `_`;
пробелы, дефисы, `/`, второй точки и имя с цифры/`_` — `400 invalid_parameter`.
Неизвестный класс — `400 invalid_parameter`; синтаксически корректное
неизвестное имя того же класса — `404 target_not_found`. `invalid_parameter`
означает невалидный класс, параметр или синтаксис имени, а не отсутствие
корректной цели.

#### Поля по классам метаданных

Успешное описание — `{success:true, object:{name, metadataName, synonym,
class, ...}}`. Остальные **верхнеуровневые поля `object`** зависят от класса:

| `class` | Поля сверх `name`, `metadataName`, `synonym`, `class` |
|---|---|
| `Константа` | `valueType` (`{types:[...]}`, не значение константы) |
| `Справочник` | Объектные коллекции |
| `Документ` | Объектные коллекции; `document` |
| `РегистрСведений` | Регистровые коллекции; `periodicity`, `writeMode`, `periodField`, `keyFields`, `filterFields` |
| `РегистрНакопления` | Регистровые коллекции; `registerKind`, `registrarTypes`, `registrarWriteRule`, `filterFields`, `readOnly`, `lineNumber`, `registrarStateFields`, `writableStandardAttributes` |
| `РегистрБухгалтерии` | Регистровые коллекции; `correspondence`, `chartOfAccounts`, `subkontoPlan`, `maxSubkonto`, `periodAdjustmentLength`, `accountingFlags`, `subkontoAccountingFlags`, `registerFields`, `lineNumber`, `periodAdjustment`, `registrarTypes`, `registrarWriteRule`, `filterFields`, `registrarStateFields`, `readOnly`, `writableStandardAttributes`, `accountRule`, `subkontoRule`, `fieldRule` |
| `ПланВидовХарактеристик` | Объектные коллекции; `referenceType`, `valueType`, `typeDescription` |
| `ПланСчетов` | Объектные коллекции; `codeMask`, `codeLength`, `descriptionLength`, `checkUnique`, `maxExtDimensionCount`, `hierarchical`, `kindField`, `accountingFlags`, `extDimensionAccountingFlags`, `extDimensionTypes` |
| `ПланВидовРасчета` | Объектные коллекции; `referenceType`, `codeType`, `codeLength`, `codeAllowedLength`, `descriptionLength`, `updateFields`, `updateValueKinds`, `codeRule`, `updateRule`, `predefined` |
| `ПланОбмена` | Объектные коллекции; `referenceType`, `codeType`, `codeLength`, `codeAllowedLength`, `descriptionLength`, `updateFields`, `updateValueKinds`, `codeRule`, `updateRule`, `predefined`, `counters` |
| `БизнесПроцесс` | Объектные коллекции; `referenceType`, `family`, `addressingAttributes`, `workflow` |
| `Задача` | Объектные коллекции; `referenceType`, `family`, `addressingAttributes`, `workflow` |

Объектные коллекции — `standardAttributes`, `attributes`, `tabularSections`;
регистровые — `standardAttributes`, `dimensions`, `resources`, `attributes`.
Элемент коллекции полей — `{name, synonym, type:{types:[...]}}` (§5.2).
Элемент `tabularSections` — `{name, synonym, standardAttributes, attributes}`;
обе коллекции полей есть и у пустой табличной части. Коллекции описывают
метаданные, а не строки. У стандартных реквизитов субконто в бухгалтерском
регистре `type.types` может быть пустым, если платформа не отдаёт тип.

- **Документ.** `document.writableStandardAttributes` содержит `Дата`,
  `Номер`; `document.nonWritableStandardAttributes` — `Ссылка`,
  `ВерсияДанных`, `ПометкаУдаления`, `Проведен`. Это правила формата
  стандартных полей, не проверка конкретной цели (§5.12).
- **Регистр сведений.** `periodicity`: `nonperiodic`, `withinSecond`,
  `withinDay`, `withinMonth`, `withinQuarter`, `withinYear`,
  `recorderPosition` или `unknown`; `writeMode`: `independent`,
  `recorderSubordinate` или `unknown`. `periodField` — описание поля `Период`
  с `dateFractions:"dateTime"` (ключ задаётся началом единицы периодичности),
  для непериодического регистра — `null`. `keyFields` — имена измерений и
  затем `Период` для периодического независимого регистра; для иного режима
  записи — `null`. `filterFields` — массив имён измерений основного отбора и
  `Период` для периодического регистра с `ОсновнойОтборПоПериоду`; может быть
  пустым. Это не допуск для §5.10–5.11.
- **Регистры накопления и бухгалтерии.** `filterFields` — `["Регистратор"]`,
  `registrarWriteRule` — `documents-only`, `registrarStateFields` —
  `["version","posted","markedForDeletion"]`, `lineNumber` —
  `read-only-positive-integer`. Для накопления `registerKind`
  — `turnovers` или `balances`, `registrarTypes` — варианты `ОписаниеТипов`
  регистратора (§5.2); `readOnly` содержит `Регистратор`, `НомерСтроки`, а
  `writableStandardAttributes` — `Период`, `Активность` и только для остатков
  `ВидДвижения`. У бухгалтерского регистра `registrarTypes` вместо полных
  типов содержит `kind`, при наличии — `referenceType` и `metadataName`,
  для документов — также `tag` вида `ДокументСсылка.<Имя>`. `readOnly`
  дополнительно содержит `УточнениеПериода`, если оно описано;
  `writableStandardAttributes` — `Период`, `Активность`, `СчетДт`, `СчетКт`.
  `correspondence` — `true`; `chartOfAccounts` и `subkontoPlan` — полные имена
  присоединённых планов; `accountingFlags` и `subkontoAccountingFlags` —
  массивы имён признаков учёта. `periodAdjustment` — `read-only-zero` при
  ненулевом `periodAdjustmentLength`, иначе `null`. Элемент `registerFields`
  имеет поля `{name, role, balance, side, accountingFlag, subkontoAccountingFlag,
  types}`; это специализированное описание проводок (§5.14), а не массив
  общих дескрипторов поля. Регистр без корреспонденции или без поддерживаемой
  схемы субконто может дать `403 operation_not_allowed` на описании, даже если
  объект найден в списке.
- **План видов характеристик.** `referenceType` —
  `ПланВидовХарактеристикСсылка.<Имя>`; `valueType` — допустимый
  метаданными тип значения (`{types:[...]}`). `typeDescription` содержит
  `field:"ТипЗначения"`, `required:true`, `encoding:"array-of-type-tags"`,
  `valueTypes` (канонические теги), `unsupportedValueTypes` (представления
  неподдержанных вариантов) и `rule`. Это описание типа, а не ссылка на
  экземпляр значения; ограничения применения см. в §5.15.
- **План счетов.** `hierarchical:true`; `kindField` — `null` или `{name:"Вид",
  type:"ВидСчета", values:["Активный","Пассивный","АктивноПассивный"]}`.
  `accountingFlags` и `extDimensionAccountingFlags` — массивы имён признаков
  учёта; `extDimensionTypes` — полное имя плана видов субконто либо `null`.
- **План видов расчёта и план обмена.** `referenceType` — соответственно
  `ПланВидовРасчетаСсылка.<Имя>` или `ПланОбменаСсылка.<Имя>`.
  `codeAllowedLength` — `fixed`/`variable`. У плана видов расчёта `codeType`
  — `string`, `number` или `unknown`, `updateFields` — `Наименование` и
  собственные подходящие скалярные реквизиты, `updateValueKinds` —
  `["string","number","boolean"]`, `predefined` — `rejected`. У плана обмена
  `codeType:"string"`, `updateFields:["Наименование"]`,
  `updateValueKinds:["string"]`, `predefined:"not-supported"`,
  `counters:"read-and-compared; not-assigned"`. Это правило записи; GET не
  читает счётчики или текущий узел.
- **Бизнес-процесс и задача.** `family` — `business-process` или `task`,
  `referenceType` — `БизнесПроцессСсылка.<Имя>` или `ЗадачаСсылка.<Имя>`.
  `addressingAttributes` — описания полей адресации (при отсутствии — `[]`).
  Блок `workflow` содержит `family`, `referenceType`, `nameField`, `nameKind`,
  `dateField`, `numberField`, `standardFlags`, `standardLinks`,
  `preservedFields`, `createFields`, `updateFields`, `addressingFields`,
  `attributeKinds`, `referenceTags`, `unsupportedFields`, `fieldRule`,
  `compositeRule`, `numberRule`, `dateRule`, `markRule`, `deleteRule`, `hooks`
  (§5.19). Бизнес-значения полей адресации или группы исполнителей GET не читает.

Оба маршрута требуют серверного допуска (§2.2). Они читают только схему:
не получают объекты или наборы записей и не выполняют запросы к бизнес-данным.
Наличие цели или поля в описании (включая подсказки `*Fields`) не выдаёт права
и не подтверждает применимость записи. Проверяйте семейство, режим, конкретную
цель и права по §5.4–5.20 и результату preview/apply.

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
| `movementKind` | `tag:"ВидДвиженияНакопления"`, `values:["Приход","Расход"]` | Специальное описание стандартного поля `ВидДвижения` регистра остатков |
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
    ],
    "document": {
      "writableStandardAttributes": ["Дата", "Номер"],
      "nonWritableStandardAttributes": ["Ссылка", "ВерсияДанных", "ПометкаУдаления", "Проведен"]
    }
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

Новая мутация `constant.set` допускается только в управляемом режиме
блокировки данных. В автоматическом/смешанном режиме preview и apply
получают fail-closed `403 operation_not_allowed` до записи preview и до
привязки ключа; уже сохранённый `previewed` в этом режиме не принимается
(§5.20). Status/GET и точный повтор терминального исхода от режима не
зависят.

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

UUID ссылки клиент получает в той же ИБ: через независимое чтение или
`result.reference` явно созданного объекта. UUID из другой ИБ,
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
и прав на цель: после аутентификации, серверного допуска, проверки владельца,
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

Новая мутация допускается только в управляемом режиме блокировки данных;
в автоматическом/смешанном режиме preview и apply отклоняются
`403 operation_not_allowed` до записи preview и до привязки ключа (§5.20).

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

Новая мутация допускается только в управляемом режиме блокировки данных;
в автоматическом/смешанном режиме preview и apply отклоняются
`403 operation_not_allowed` до записи preview и до привязки ключа (§5.20).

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
`directHttp.catalogGroups`.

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
- новая мутация допускается только в управляемом режиме блокировки данных;
  в автоматическом/смешанном режиме preview и apply отклоняются
  `403 operation_not_allowed` до записи preview и до привязки ключа (§5.20).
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

Три вида адресуют одну строку табличной части существующего элемента
справочника. В `info.operations`/`admission.operations` их нет; объявление — `directHttp.catalogRows` (§4), серверный допуск структурный и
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
- новая мутация допускается только в управляемом режиме блокировки данных;
  в автоматическом/смешанном режиме preview и apply отклоняются
  `403 operation_not_allowed` до записи preview и до привязки ключа (§5.20).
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

### 5.8. Каталожные операции `descriptorVersion: 2` (прямой HTTP)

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
    "fields": {"Наименование": "AIDW-переименован"}
  }
}
```

- Цель — точное имя корневого справочника в метаданных ИБ, не служебный
  `AIR_*` и не другая неподдерживаемая цель. Тип ссылки обязан соответствовать
  `target`, UUID — существующему объекту нужного вида. Группа возможна только
  при иерархии групп и элементов. Для preview и новой мутации apply проверяются
  штатные права; `ordinary` — единственный режим. Новая мутация допускается
  только в управляемом режиме блокировки данных; в автоматическом/смешанном
  режиме preview и apply отклоняются `403 operation_not_allowed` до записи
  preview и до привязки ключа (§5.20).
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
  потомком.
- Владелец v2 представляется только точной ссылкой семейства `Справочник`,
  `Документ` или `ПВХ` (либо отсутствием). Иной стандартный владелец
  (например, счёт, вид расчёта или узел обмена) не расширяет общий codec:
  preview отклоняется fail-closed `403 operation_not_allowed`; предметных
  проверок `delete` это не добавляет.
- Пропущенные поля **не присваиваются сервисом**. Проверяемая проекция
  `postconditions` — `Наименование`, `ЭтоГруппа`, `ПометкаУдаления`,
  применимые `Владелец`/`Родитель` и переданные либо поддержанные собственные
  реквизиты (`string`/`number`/`boolean`/точная ссылка). Стандартный `Код` и
  табличные части в неё не входят; реквизиты неподдержанных типов (дата,
  перечисление, неподдержанный составной) не проверяются. Если штатный hook
  изменит поле вне проекции, applied этого не обнаружит: полная неизменность
  объекта не обещается.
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
неизменность ссылки, владельца/пропущенного родителя (если применимы) и полей
проверяемой проекции; поля вне проекции не проверяются. Финальный apply под
транзакцией перечитывает цель и сравнивает
сохранённый снимок (CAS); для update повторно проверяет схему и зависимости. Успех update
и пометки возвращает `{target, reference, state}` с фактическим состоянием;
успех delete — `{target, reference, exists:false}`. `GET` и точный повтор
читают сохранённый итог, не восстанавливая его из текущих данных.

`schemaVersion: 1`, URL и тела apply/status не меняются. Версия сохраняется
вместе с планом: apply, повтор и status не выбирают её заново. Несовместимый
незавершённый план не переводится на другую версию автоматически.
При неопределённом исходе сначала запросите status и независимо прочитайте
цель, не повторяйте мутацию автоматически.

### 5.9. Создание элемента справочника по метаданным (`object.create`, `mode`)

`object.create` сохраняет прежнюю форму без `mode`. Явный
`parameters.mode: "ordinary"|"load"` — opt-in только для
`objectKind:"element"` точного корневого `Справочник.<Имя>`; в этом opt-in
группа, ПВХ, несуществующая цель и `AIR_*` получают отказ. Отсутствие `mode` оставляет
прежние проверки, план, результат и формат apply;
`descriptorVersion` `object.create` остаётся `1`, объявление — только
`info.directHttp.objectCreate`.

Новая мутация `object.create` (включая metadata-режим) допускается только в
управляемом режиме блокировки данных; в автоматическом/смешанном режиме
preview и apply отклоняются `403 operation_not_allowed` до записи preview и
до привязки ключа (§5.20). Служебный доступ проверяется до резервации, в том
числе для терминального точного повтора; allowlist, живая цель и права —
только для новой мутации. Точный повтор терминального исхода и GET читают
сохранённые target/reference/objectKind/hash без живой схемы. Отсутствие
`format` в сохранённом плане — legacy-форма; точный
`object-create-metadata-v1` допускает только элемент справочника; неизвестный
`format` не откатывается к legacy.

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
автоматического повтора.

Имя метаданных платформы допускает до 80 символов, поэтому для opt-in
`ResultReference` расширен до 256; новый предел применяется только к
opt-in-цели и чтению её результата. Прежние значения, admission других видов
и каталожных операций v2 не меняются. Изменение входит в описываемый контракт; при обновлении
ранней версии проверьте необходимость реструктуризации и выполните
проверку и применение CFE в согласованной ИБ.

### 5.10. Записи регистров сведений: `information_register.record.create`/`update`/`delete` (прямой HTTP)

Три вида адресуют одну запись **независимого** регистра сведений
по полному типизированному ключу. Поддержаны непериодический регистр и
периодический с `Секунда`, `День`, `Месяц`, `Квартал` или `Год`. В
`info.operations`/`admission.operations` их нет;
объявление — `directHttp.informationRegisterRecords` (§4), серверный допуск
структурный и проверяется на каждом preview/apply. Это не API чтения, не
движения подчинённого регистратора; ограниченная наборная запись по явному
основному отбору — отдельный срез §5.11.

Общее:

- `target` — точное `РегистрСведений.<Имя>` из метаданных подключённой ИБ,
  не `AIR_*`; иначе `403 operation_not_allowed`/`404 target_not_found`.
  `РежимЗаписи` цели обязан быть `Независимый`; периодичность `Позиция
  регистратора` и подчинение регистратору не адресуются (`403
  operation_not_allowed`). Непериодический регистр должен иметь хотя бы
  одно измерение; периодический может адресоваться одним `Период`. Имена
  регистров в коде не перечисляются.
- Режим управления блокировкой данных конфигурации не является отказом.
  В `Управляемом` режиме сервис ставит прежнюю явную исключительную
  блокировку полного ключа. В `Автоматическом` и смешанном
  (`АвтоматическийИУправляемый`) явная `БлокировкаДанных` запрещена
  платформой, поэтому используется параметризованный `ДЛЯ ИЗМЕНЕНИЯ` по
  точному ключу до чтения менеджером. Режим ИБ не меняется и не
  переключается на ошибке; legacy-виды эта ветка не затрагивает.
- `parameters.mode` обязателен и принимается только точным литералом
  `"ordinary"`; отсутствие, `load`, другое значение или опечатка — `400
  invalid_parameter`. Режим не переключается автоматически.
- `key` — объект, содержащий **все измерения, а для периодического ещё и
  `Период`, и только их**. Каждое значение — typed-v1 §5.4:
  `{"type":"...","value":...}` либо
  `{"type":"<ссылочный тег>","clear":true}` для пустой ссылки/перечисления.
  `Период` передаётся как `{"type":"Дата","value":"YYYY-MM-DDTHH:MM:SS"}`:
  дата-время с секундами, без часового пояса, непустая и равная началу
  единицы периодичности (`НачалоДня`/`НачалоМесяца`/`НачалоКвартала`/
  `НачалоГода`; для `Секунда` — тождество без долей секунды). Иное значение
  — `400 invalid_parameter`; это же нормализованное значение используется
  блокировкой, менеджером, строгим запросом, постусловием и планом.
  Пропуск измерения, лишнее имя, `set`, `null`, неизвестный/неподдержанный
  тип — `400 invalid_parameter`; отсутствие права чтения точной ссылки —
  `403 user_not_admitted`, отсутствующая ссылка — `409 conflict`. Полный
  ключ отделён от ресурсов и реквизитов; поле ключа, включая `Период`, в
  `fields` не принимается. Незаполненность измерения проверяется только при
  `ЗапрещатьНезаполненныеЗначения` и штатной `ЗначениеЗаполнено`: для
  `Булево` `Ложь` считается заполненной, для строки пробельная строка —
  нет, ноль, пустая дата и пустая ссылка — нет. Самодельные правила
  незаполненности не применяются.
- `fields` — только ресурсы и прикладные реквизиты регистра. Для `create`
  `fields` обязателен и должен **явно** содержать все ресурсы и прикладные
  реквизиты: произвольные умолчания менеджера не используются, а полный
  снимок постусловия задаётся клиентом. Для `update` — непустой набор
  переданных полей; для `delete` `fields` не принимается. Стандартные поля
  (`Регистратор`, `Активность`, `НомерСтроки`) и служебные `AIR_*` не
  адресуются; `Период` адресуется только через `key`. Неизвестное имя —
  `400 invalid_parameter`.
- Поддержаны значения `string`, `number`, `boolean`, `date`, `reference`
  (`СправочникСсылка`, `ДокументСсылка`,
  `ПланВидовХарактеристикСсылка`) и `enum` по typed-v1 §5.4. Если хотя бы
  одно измерение, ресурс или прикладной реквизит не имеет поддержанного
  варианта, либо фактическое значение не представимо (в том числе
  `Неопределено`), preview отказывает с `403 operation_not_allowed`; это
  ограничение среза, а не свойство платформы. Составные типы допускаются
  только при явном выборе поддержанного варианта в `type`.
- `create` требует отсутствия записи по полному ключу, `update`/`delete` —
  наличия; иначе `409 conflict` до записи. Upsert, автопометки и снятия
  пометки удаления нет; регистр сведений не помечается.
- Права проверяются на preview, под блокировкой резервации (новая мутация) и
  повторно в финальной транзакции: `Чтение` и `Изменение` цели обязательны
  для всех трёх видов. Отдельных прав `Добавление`/`Удаление` для записи
  регистра сведений нет. Ошибка чтения не превращается в отсутствие записи;
  чтение штатным менеджером и точным запросом должно дать согласованный
  результат. Утверждение о «скрытии RLS» без нативного доказательства не
  публикуется; при несовпадении менеджера и запроса операция получает
  `409 conflict`, а не «отсутствие». Preview и apply адресуют ключ в области
  данных фактического исполнительного контекста (§2.2); одинаковые key и снимок
  в разных сеансах не доказывают неизменность или эквивалентность области.
  Отдельная проверка участия в разделителях не вводится: область выбирает
  платформа.

План preview (`format:"information-register-record-v1"`,
`mode:"ordinary"`, `valueEncoding:"typed-v1"`, `target`, `periodicity`,
`key`):

- `create`: `precondition:{exists:false}`, `changes:{fields:{...}}`,
  `postconditions:{exists:true,record:{...}}`.
- `update`: `precondition:{exists:true,record:{...}}`,
  `changes:{fields:{...}}`, `postconditions:{exists:true,record:{...}}`.
- `delete`: `precondition:{exists:true,record:{...}}`,
  `changes:{exists:false}`, `postconditions:{exists:false}`.

`periodicity` — `nonperiodic`, `withinSecond`, `withinDay`, `withinMonth`,
`withinQuarter` или `withinYear`; новые планы сохраняют его. `record-v1` без
этого поля — прежний план непериодического регистра: для непериодической
цели он допускается, для периодической несовместим (`409 conflict`, нужен
новый preview). Проверка периодичности/совместимости плана выполняется в
резервации до привязки ключа: отказ — preflight `409 conflict`, операция
остаётся `previewed`, idempotency-ключ не привязан. GET/status и точный
терминальный replay читают сохранённый результат без живой схемы; поле
периода в ключе там восстанавливается из сохранённой формы.

`record` — полный снимок всех ресурсов и прикладных реквизитов в форме
`{"set":true,"type":...,"value"/"clear":...}`; `key` в плане — typed-v1 без
служебной метки `set`. Формы плана проверяются вложенно и точно; тот же
план — единственный источник ключа, полей и снимков на apply. Приватные
копии в записи операции сверяются с планом до мутации; расхождение — `409
conflict`. Публичный план показывает собственную запись цели; соседние
записи не читаются и в план не попадают.

В финальной транзакции:

1. строка операции блокируется: в `Управляемом` режиме — явной
   `БлокировкаДанных`; в `Автоматическом`/смешанном — параметризованным
   `ДЛЯ ИЗМЕНЕНИЯ` существующей строки. Резервация в `Управляемом` режиме
   блокирует ещё и таблицу привязок ключей, а в автоматическом — существующую
   строку привязки по точному коду; впервые создаваемая привязка опирается на
   штатную проверку уникальности кода справочника (`CheckUnique=true`).
   Атомарность физического уникального индекса при одновременной первой
   привязке не доказана; конфликт или исключение платформы откатывает
   резервацию, apply не повторяется и не вызывает финал, исход читается через
   status;
2. **точный ключ** блокируется до чтения менеджером: в `Управляемом`
   режиме — исключительной managed-блокировкой
   `РежимБлокировкиДанных.Исключительный` с `УстановитьЗначение` по каждому
   полю ключа (измерения и `Период`), включая ещё отсутствующий ключ
   `create`; в `Автоматическом`/смешанном — параметризованным
   `ДЛЯ ИЗМЕНЕНИЯ` по тем же полям. В автоматическом режиме нативный
   `ДЛЯ ИЗМЕНЕНИЯ` в файловом варианте блокирует таблицы, в
   клиент-серверном — выбранные строки; универсальной гарантии блокировки
   отсутствующего ключа/промежутка (gap lock) нет. Для `create` создание
   защищает `Записать(Ложь)`. Поведение зависит от СУБД и RLS; это не
   доказанная изоляция от любого писателя;
3. до первой штатной записи разбираются цель, живая схема, сохранённые
   значения, ключ и поля; несовместимая схема/форма плана, полей или
   фактического снимка — `409 conflict`, а именованный отказ прав
   `user_not_admitted` сохраняется как `403`, не подменяется конфликтом;
4. фактический слот проверяется строгим ограниченным (`ВЫБРАТЬ ПЕРВЫЕ 2`)
   параметризованным запросом по всем измерениям и `Периоду` без `РАЗРЕШЕННЫЕ`:
   сохранённые значения измерений сравниваются с ключом точным typed-v1
   сравнением. Более одной строки, исключение запроса, расхождение
   сохранённого значения (включая регистр символов/концевые пробелы) или нестыковка
   с менеджером — `409 conflict`, а не «отсутствие»; сырой SQL не
   используется;
5. текущая запись читается штатным менеджером; для `update`/`delete`
   полный снимок обязан совпасть с сохранённым, для `create` запись обязана
   отсутствовать; ошибка представимости фактического снимка и любое
   расхождение до записи — `409 conflict` без записи;
6. выполняется ровно одна штатная операция менеджера записи: новый
   менеджер и `Записать(Ложь)` для `create`; считанный менеджер и
   `Записать(Ложь)` для `update`; считанный менеджер и `Удалить()` для
   `delete`;
7. запись перечитывается **новым** менеджером и тем же строгим запросом:
   `create`/`update` обязаны дать полный ожидаемый снимок, `delete` —
   отсутствие записи в эквивалентном слоте. После первой штатной записи или
   удаления любая ошибка/расхождение — подтверждённый rollback и terminal
   `failed`/`500 apply_failed`; 409 после этого не выдаётся.

Обработчики `ПередЗаписью`/`ПриЗаписи` и подписки не отключаются;
`ОбменДанными.Загрузка` не выставляется. Если обработчик меняет ожидаемую
запись, операция не подтверждается; исключение обработчика не превращается
в успех и не доказывает изоляцию. Managed-блокировка сериализует только
писателей, соблюдающих ту же блокировку. Автоматическая `ДЛЯ ИЗМЕНЕНИЯ`
в файловом варианте блокирует таблицы, в клиент-серверном — выбранные
строки, и удерживает их до commit в пределах возможностей СУБД и видимости
RLS; универсальной гарантии gap lock для отсутствующего ключа/промежутка
нет. Писатель, работающий без этой блокировки, не исключается; остаточный
риск принимает вызывающий администратор.

Результат: `create`/`update` — `{target, key, record}` (перечитанный
полный снимок `record`, ключ в typed-v1 без `set`); `delete` —
`{target, key, exists:false}`. `resultValueHash` — SHA-256 сохранённого
`result`; `audit.resultReference` для записи регистра всегда `null`, потому
что у записи нет типизированной ссылки. GET/status и точный replay
терминального исхода читают сохранённый результат без живой схемы и без
проверки прав цели; владелец операции и служебные права проверяются.
Для новой мутации права и пригодность цели проверяются под блокировкой
резервации и повторно в финале. Именованный отказ `403 user_not_admitted`/
`operation_not_allowed` в финале сохраняется как код терминального исхода,
а не подменяется `500`.

Пример preview создания (синтетический; `<...>` — подстановки):

```json
{
  "schemaVersion": 1,
  "operationKind": "information_register.record.create",
  "parameters": {
    "mode": "ordinary",
    "target": "РегистрСведений.<Имя>",
    "key": {
      "<Измерение>": {"type": "Строка", "value": "<значение>"}
    },
    "fields": {
      "<Ресурс>": {"type": "Строка", "value": "<значение>"}
    }
  }
}
```

`update` передаёт тот же `mode`/`target`/`key` и непустой `fields`;
`delete` — только `mode`/`target`/`key`. Для периодического регистра в `key`
дополнительно входит
`"Период": {"type":"Дата","value":"YYYY-MM-DDTHH:MM:SS"}`. Ошибки: `400 invalid_parameter` —
ключ/поля/значение/лишняя форма/mode; `403 operation_not_allowed` — цель,
неподдержанная периодичность, режим записи, подчинение регистратору или
фактическая форма/значение не поддерживаются; `403 user_not_admitted` — нет прав на
цель/чтение ссылки; `404 target_not_found` — регистра нет на preview; `409
conflict` — запись уже есть/уже отсутствует, состояние, ключ, поля или
фактический слот изменились, сохранённый план несовместим. Несовместимость
периодичности/сохранённого плана, обнаруженная в резервации до
binding/`in_progress`, — preflight `409 conflict` в обычном error-конверте:
операция остаётся `previewed`, idempotency-ключ не привязан, нужен новый
preview. В финале, после `in_progress`, несовместимость плана/живой
схемы/CAS — сохранённый terminal `failed/409`; точный повтор отдаёт
`deduplicated` `failed`. Именованный `403` сохраняется; отказ штатной записи,
удаления или постусловия после подтверждённого rollback — terminal
`failed/500 apply_failed`. Точные тексты не гарантируются, конверт кода — да.

**Граница нативной проверки.** Для независимого регистра `КурсыВалют`
с периодичностью «День» на File-ИБ `8.3.27.2214` проверены preview без
записи, создание и изменение по полному ключу, конфликт устаревшего плана,
точный повтор, status/аудит и независимое чтение. `record.delete`, другие
периодичности, СУБД и многосеансовая конкурентность не проверялись.

### 5.11. Набор записей регистра сведений: `information_register.set.append`/`replace` (прямой HTTP)

Два вида изменяют **весь ограниченный набор** записей независимого
регистра сведений по явному отбору. В `info.operations`/`admission.operations`
их нет; объявление — `directHttp.informationRegisterSets`
(§4), серверный допуск структурный и проверяется на каждом preview/apply.

Общее:

- `target` — точное `РегистрСведений.<Имя>` из метаданных подключённой ИБ,
  не `AIR_*`; `РежимЗаписи` — `Независимый`; периодичность — непериодический
  или `Секунда`/`День`/`Месяц`/`Квартал`/`Год`; `Позиция регистратора` и
  подчинение регистратору не адресуются. Проверки те же, что в §5.10.
- `filter` — обязательный **непустой** объект. Допустимы только поля
  основного отбора регистра: измерения с `ОсновнойОтбор = Истина` и
  стандартный `Период`, если у регистра `ОсновнойОтборПоПериоду = Истина`
  (в metadata GET это `filterFields`). Отбор может быть подмножеством
  этих полей, но не может быть пустым: пустой `filter` не превращается в
  «весь регистр» и отклоняется до любого чтения или записи. Платформенный
  `Отбор` набора записей поддерживает только равенство, поэтому каждое
  значение — typed-v1 §5.4 с установленным значением; `Период`
  нормализуется к началу единицы периодичности по §5.10. Имя поля
  сверяется **точно** с именем метаданных (регистр символов и концевые
  пробелы значимы), а не регистронезависимым доступом; поля собираются в
  порядке метаданных. Неизвестное поле, имя с другим регистром или лишняя
  форма — `400 invalid_parameter`; у цели нет основного
  отбора — `403 operation_not_allowed`.
- `records` — массив объектов ровно `{key,fields}`. `key` содержит **все**
  измерения и `Период` для периодического (полный ключ §5.10) и обязан
  точно совпасть с `filter` по каждому его полю; `fields` **явно** содержит
  все ресурсы и прикладные реквизиты. Пропуск, лишнее/алиасное имя, поле
  ключа в `fields`, несовпадение с отбором или повтор полного ключа внутри
  `records` — `400 invalid_parameter`. Для `append` нужно от 1 до 100
  записей; для `replace` — от 0 до 100 (пустой `replace` допустим и удаляет
  только строки области); больше 100 — `413 request_too_large`. Итоговая
  область после операции тоже не более 100:
  `append`, увеличивающий область сверх предела, отклоняется на preview
  (`413`), а не усекается. Карты `key`/`fields` нормализуются в порядке
  метаданных; повтор полного ключа отклоняется и при другом порядке
  ключей во входном JSON. Сравнение строк в сервисе точное, поэтому ключи,
  различающиеся только регистром символов, не объявляются дублем;
  native collation бизнес-ключа может отклонить такую запись.
- `parameters.mode` обязателен и принимается только точным литералом
  `"ordinary"`. Режим загрузки, upsert и автоматическое замещение не
  включаются.
- Права — `Чтение` и `Изменение` цели на preview, под резервацией новой
  мутации и повторно в финале. Ошибка чтения не превращается в отсутствие
  строки; неизменность видимой области проверяется полным снимком.

Смысл видов:

- `append` — добавить переданные записи к уже существующим. Каждый полный
  ключ обязан отсутствовать в области; совпадение с существующей записью —
  `409 conflict` до записи. Существующие строки не изменяются и не
  замещаются.
- `replace` — заменить всю область: существующие строки области удаляются,
  записываются переданные. Пустой `records` удаляет только строки,
  попавшие в `filter`.

План preview: `format:"information-register-set-v1"`, `mode:"ordinary"`,
`valueEncoding:"typed-v1"`, `target`, `periodicity`, `filter`,
`filterFields`, `precondition:{count,records}`, `changes:{operation,records}`,
`postconditions:{count,records}`. `precondition`/`postconditions` — полная
карта области `[{key,record}]`, где `record` — полный снимок всех ресурсов
и прикладных реквизитов с `set:true`, а `key` — typed-v1 без `set`. Записи
нормализованы по ключу (порядок строк не значим). `changes.records` —
входные записи `[{key,fields}]` с typed-v1 без `set`. План неизменяем;
`precondition` — ожидаемое состояние области, `changes` — операция,
`postconditions` — желаемое состояние. Для `append` желаемое состояние —
ожидаемое плюс входные записи; для `replace` — ровно входные записи.
`filterFields` — имена полей, реально входящих в `filter`, в порядке
метаданных; полный набор допустимых полей — `filterFields` в metadata
GET (§5.2), и `filter` может быть его непустым подмножеством.

Preview не пишет. До первого чтения области создаётся native-набор, в него
устанавливается тот же `Отбор`, затем перебираются фактические
`.Имя`/`.Значение`/`.Использование`: все поля `filter` должны быть активны
и совпасть typed-v1, а дополнительный активный элемент измерения/`Периода`
отклоняется как неожидаемый business-отбор. Служебные элементы платформы,
не являющиеся измерениями регистра, отдельным admission-условием не
проверяются. На preview это `403 operation_not_allowed`, в финале —
`409 conflict` до записи. Область читается **строгим ограниченным** параметризованным
запросом по всем измерениям/`Периоду` и всем ресурсам/реквизитам:
`ВЫБРАТЬ ПЕРВЫЕ 101` без `РАЗРЕШЕННЫЕ`, затем сохранённые значения
сравниваются с `filter` точным typed-v1 сравнением (включая регистр
символов и концевые пробелы). Если платформенное равенство вернуло строку,
которая точному отбору не соответствует, это `409 conflict`, а не
расширение области: иначе замена могла бы удалить чужую строку. Больше
100 строк области — `413 response_limit_exceeded` на preview; на apply —
`409 conflict` (сохранённый план несовместим). `Набор.Прочитать()` не
используется: ограниченный запрос является источником области, а не
неограниченное чтение набора. Публичные helper-ы БСП
`ЗаписиНабораИзБазыДанных`/`ИзменениеЗаписейНабора` не применяются: их
проекция/разница не даёт ни ограниченного состава, ни CAS, ни точного
результата. Фактически прочитанные ключ и запись каждой строки области
обязаны полностью представляться typed-v1; неустановленный фактический
снимок отклоняется уже на preview (`403 operation_not_allowed`), а не
становится несовместимым планом на apply.

Чтение и запись используют фактический исполнительный контекст (§2.2).
В выпущенной v0.5.0 они происходят в области данных текущего сеанса, где
действуют права и RLS вызывающего. При операторском допуске его права и
RLS не ограничивают делегированное действие. Это не гарантия работы
через разделители данных: сервис не читает условие разделения, не вводит
отдельный guard и не доказывает полную видимость строк.
Одинаковые видимые `filter` и снимок в разных сеансах не доказывают
неизменность или эквивалентность области; нативный прогон этого не заменяет.

Apply:

1. До резервации проверяются допуск, владелец, пригодность цели, живой
   основной отбор и неизменяемый план; несовместимость — preflight `409
   conflict`, операция остаётся `previewed`, idempotency-ключ не привязан.
2. В финальной транзакции в `Управляемом` режиме ставится исключительная
   явная `БлокировкаДанных` на регистр с `УстановитьЗначение` по каждому
   полю `filter`. Эти же поля входят в точечную блокировку §5.10, поэтому
   блокировки области и точки конфликтуют. В `Автоматическом`/смешанном
   режиме явная блокировка запрещена, отдельного блокирующего запроса до
   CAS нет: само финальное CAS-чтение выполняется
   `ВЫБРАТЬ ПЕРВЫЕ 101` по всей проекции `ДЛЯ ИЗМЕНЕНИЯ`. Предел
   ограничивает чтение существующих строк, но не доказывает gap/area lock
   для пустого диапазона.
3. До первого SQL-чтения области создаётся native-набор и устанавливается
   тот же `Отбор`; фактические `.Имя`/`.Значение`/`.Использование`
   сверяются так же, как на preview. Набор сохраняется для CAS/записи.
   Неожидаемый активный business-отбор — отказ; служебные элементы
   платформы вне измерений отдельно не допускаются и не запрещаются.
4. Область перечитывается (в `Автоматическом` — тем же ограниченным
   `ДЛЯ ИЗМЕНЕНИЯ`-запросом) и должна **точно** совпасть с `precondition`
   (полная карта, не порядок строк); иначе `409 conflict` без записи.
5. В тот же набор штатно добавляются записи; для каждой назначенной строки
   полный ключ и полный набор ресурсов/реквизитов сверяются с планом
   снимками typed-v1, активный отбор проверяется повторно. Выполняется
   ровно одна операция `Набор.Записать(Ложь)` для `append` или
   `Записать(Истина)` для `replace`; `ОбменДанными.Загрузка` не
   выставляется, обработчики и подписки не отключаются.
6. Область перечитывается и должна точно совпасть с `postconditions`.
   После первой штатной записи расхождение/ошибка не выдаётся за успех.
   HTTP 500 `apply_failed` и terminal `failed` возможны только при
   подтверждённом rollback; если платформа не подтвердила откат,
   lifecycle оставляет `unknown`/`outcome_unknown`, а не объявляет откат.

Результат: `{target,filter,count,records:[{key,record}]}` — перечитанная
вся область после записи; `key` в typed-v1 без `set`, `record` — полный
снимок. `resultValueHash` — SHA-256 сохранённого `result`;
`audit.resultReference` для набора всегда `null`. GET/status и точный replay
терминального исхода читают сохранённый результат без живой схемы и без
проверки прав цели.

**Конкурентность и граница гарантии.** В `Управляемом` режиме область
защищена явной блокировкой, конфликтующей с точечной. В файловом варианте
автоматическая блокировка блокирует таблицы и транзакция Serializable по
руководству платформы. В клиент-серверном `Автоматическом` режиме уровень
изоляции зависит от СУБД: для части СУБД это Repeatable Read, где
само финальное CAS-чтение `ВЫБРАТЬ ПЕРВЫЕ 101` по всей проекции
выполняется `ДЛЯ ИЗМЕНЕНИЯ`: оно блокирует прочитанные строки, но не
доказывает gap/area lock; в этом пределе покрываются все существующие
видимые строки области, но пустой диапазон и конкурентная вставка не
получают универсальной gap-гарантии. Фантомная вставка между CAS и
`Записать(Истина)` может быть не видна повторному чтению и всё же попасть
под замещение. Postcondition доказывает только видимую карту, не
отсутствие такого фантома. Это остаточный риск вызывающего администратора;
универсальная сериализация и переносимость между разными областями сеанса
не обещаются. Сервис не вводит отдельный managed-only guard и не отключает
обработчики.

**Граница нативной проверки.** Для `КурсыВалют` на File-ИБ `8.3.27.2214`
независимым чтением подтверждены добавление к непустой области, замещение
и пустое замещение только собственных строк. Пустой отбор отклонён, план
с устаревшим составом дал `409 conflict` без замещения. Проверка не доказывает
изоляцию между сеансами, областями данных или на других СУБД.

Пример preview добавления (синтетический):

```json
{
  "schemaVersion": 1,
  "operationKind": "information_register.set.append",
  "parameters": {
    "mode": "ordinary",
    "target": "РегистрСведений.<Имя>",
    "filter": {
      "Период": {"type": "Дата", "value": "YYYY-MM-DDT00:00:00"}
    },
    "records": [
      {
        "key": {
          "<Измерение>": {"type": "Строка", "value": "<значение>"},
          "Период": {"type": "Дата", "value": "YYYY-MM-DDT00:00:00"}
        },
        "fields": {
          "<Ресурс>": {"type": "Строка", "value": "<значение>"}
        }
      }
    ]
  }
}
```

### 5.12. Документы: `document.create`/`update`/`mark_deleted`/`delete` (прямой HTTP)

Четыре вида — `document.create`, `document.update`,
`document.mark_deleted`, `document.delete` — меняют документ обычной
записью: шапку и несколько табличных частей одной операцией. В
`info.operations`/`admission.operations` их нет;
объявление — `directHttp.documents` (§4), серверный допуск структурный и
проверяется на каждом preview/apply. Отдельных write-маршрутов нет:
используются те же `preview`/`apply`/`status`.

Общее:

- `target` — точное `Документ.<Имя>` из метаданных подключённой ИБ, не
  `AIR_*`. `descriptorVersion` не передаётся: отсутствие поля означает
  версию `1` (`schemaVersion` остаётся `1`).
- `parameters.mode` обязателен и принимается только точным литералом
  `"ordinary"`. Режим загрузки не включается.
- `create` не принимает `reference`; `update`/`mark_deleted`/`delete`
  требуют точную типизированную ссылку
  `{"type":"ДокументСсылка.<Имя>","value":"<uuid>"}`. Ссылка проверяется по
  точному тегу цели, праву чтения и существованию; поиск по представлению,
  подстановка и автосоздание не выполняются.
- Шапка (`fields`) — непустой объект typed-v1. Допустимы прикладные
  реквизиты и стандартные `Дата`/`Номер`; `Ссылка`, `ВерсияДанных`,
  `ПометкаУдаления`, `Проведен` и имена табличных частей отклоняются.
  `Проведен` не присваивается, проведение и отмена проведения не
  вызываются. `ОбменДанными.Загрузка` выставляется только opt-in
  `object.create` и к документам не применяется.
- `tabularSections` — массив объектов `{name, action, rows}`. Имя ТЧ
  сверяется точно с метаданными; одна ТЧ указывается не более одного раза.
  `action` — `append`, `update` или `replace`; отсутствие ТЧ в запросе
  означает «не менять», явная очистка — только `replace` с `rows:[]`.
  `append`/`update` требуют не менее одной строки. `create` допускает
  `append`/`replace`, `update` строк — только для существующего документа.
- `append`/`replace`: `rows` — массив `{fields}`; `fields` непустой
  typed-v1 по колонкам ТЧ. `update`: `rows` — массив
  `{selector, fields}`, где `selector` — `{rowNumber, expectedFields}`:
  номер строки с единицы и снимок ожидаемых колонок, который обязан
  однозначно совпасть с этой позицией. Селекторы всех строк проверяются до
  записи и должны быть уникальны; номер строки — позиция на момент preview,
  а не постоянный идентификатор.
- Права: `create` — `Добавление` и `Чтение`; `update`/`mark_deleted` —
  `Изменение` и `Чтение`; `delete` — `Удаление` и `Чтение`. Право
  `Проведение`/`ОтменаПроведения` не требуется и не проверяется.
  Обработчики и подписки записи активны.
- В текущих исходниках для `document.create` и `document.update` нельзя
  явно запросить ТЧ, если имя хотя бы одной колонки начинается с `AIR_`
  без учёта регистра. GET снимка редактирования помечает такую ТЧ как
  `unsupported` с причиной `unsupported_columns`. Запрос страницы и preview
  возвращают `403 operation_not_allowed`. Проверка охватывает всю ТЧ,
  даже если переданы только обычные поля или `replace` с `rows:[]`.
  При обновлении пропущенная ТЧ по-прежнему проверяется по `rowCount` и
  `digest` всех строк, включая представимые служебные колонки.
- Поддержаны только реквизиты шапки и колонки ТЧ, представимые typed-v1
  (§5.4). Запрошенная ТЧ обязана быть полностью представима: иначе preview
  отклоняется (`403 operation_not_allowed`). Пропущенная ТЧ с
  непредставимой колонкой допускается, только если она пуста: её
  неизменность доказывается числом строк и реальным SHA-256 пустого набора;
  непустая такая ТЧ отклоняется, потому что сохранность нельзя проверить.
  Для `mark_deleted` действует то же правило: пустые непредставимые ТЧ не
  мешают пометке. Снимок шапки содержит только фактически представимые поля;
  его проекция сохраняется в предусловии и проверяется при replay.
  Переданные колонки строк обязаны сохраниться: если обработчик
  пересчитывает их в другое значение, операция отклоняется. Сервис не
  пересчитывает суммы и не угадывает значения непереданных колонок; у
  native-кандидата `BeforeWrite` заполняет шапку `СуммаДокумента`, а также
  договор и тару; суммы строк автоматически не пересчитываются — передавайте
  согласованные `Сумма`/`СуммаНДС` строк и не передавайте `СуммаДокумента`
  шапки.

Смысл видов:

- `create` — новый документ, `Проведен` и `ПометкаУдаления` остаются
  `Ложь`. Одна штатная `Записать(РежимЗаписиДокумента.Запись)`.
- `update` — изменение существующего документа по точной ссылке. `fields`,
  `tabularSections` или оба; update без единого изменения отклоняется
  (`400 invalid_request`). Одна штатная
  `Записать(РежимЗаписиДокумента.Запись)`. Обычное изменение допускается и
  для **уже проведённого** документа: `Запись` не проводит и не отменяет
  проведение, фактический `Проведен` сохраняется и обязан совпасть с
  ожидаемым, иначе операция отклоняется. Это не проведение/отмена проведения
  и не гарантия учётной согласованности движений с изменёнными реквизитами;
  hooks активны, последствия для учёта — ответственность администратора.
  Успешный `preview` такого изменения содержит верхнеуровневый массив
  `warnings` с элементом `{code:"document_movements_not_recalculated",message:"…"}`.
  Для непроведённого документа поля `warnings` нет. Предупреждение не входит
  в сохранённый план и не меняет `apply`, точный повтор или `status`.
- `mark_deleted` — `Объект.УстановитьПометкуУдаления(Истина)`: у
  `ДокументОбъекта` метод принимает **один** параметр (не каталожную форму
  с `ВключаяПодчиненные`). По документации платформы пометка проведённого
  документа отменяет проведение; чтобы не менять `Проведен` молча,
  `mark_deleted` проведённого документа отклоняется на preview
  (`403 operation_not_allowed`), а не выполняется с неявной отменой.
- `delete` — один штатный `Объект.Удалить()` по точной ссылке без
  предварительной пометки. Физическое удаление проведённого документа
  может убрать его движения, поэтому `delete` проведённого документа
  отклоняется на preview (`403 operation_not_allowed`), а не отменяет
  проведение неявно. Под блокировкой версия и флаги перепроверяются CAS:
  документ, проведённый после preview, получает `409 conflict` без
  удаления. Непроведённый документ удаляется без дополнительных предметных
  проверок пометки, ссылок, детей или предопределённости; метод не
  проверяет ссылочную целостность, и сервис её не гарантирует.

План preview — `format:"document-v1"`, `mode:"ordinary"`,
`valueEncoding:"typed-v1"`, `target`, `operation`, `precondition`,
`requested`, `changes`, `postconditions`.
`precondition` содержит точную ссылку, `version` (непрозрачный
`ВерсияДанных`) и флаги `{posted,markedForDeletion}`; для `update` —
дополнительно ожидаемые значения запрошенных полей шапки и ТЧ, для
`mark_deleted`/`delete` — только ссылку, версию и флаги, для `create` —
только `{"exists":false}`.
`requested` — канонический запрос
(шапка и действия ТЧ), `changes` — вычисленное действие (включая
`unchanged` для неназванных ТЧ), `postconditions` — желаемое состояние.
Не заданные в запросе колонки новых строк не предсказываются: платформа
определяет их значения при записи, поэтому для `append`/`replace`
показываются переданные поля и счётчики строк. Для `update` показываются
номер строки и переданные колонки; остальные значения строки не
предсказываются — их может пересчитать конкретный обработчик, а у
native-кандидата суммы строк не пересчитываются. Пропуск поля означает
«не менять».

Пример preview обновления (синтетический):

```json
{
  "schemaVersion": 1,
  "operationKind": "document.update",
  "parameters": {
    "mode": "ordinary",
    "target": "Документ.<Имя>",
    "reference": {"type": "ДокументСсылка.<Имя>", "value": "<uuid>"},
    "fields": {"Комментарий": {"type": "Строка", "value": "<текст>"}},
    "tabularSections": [
      {
        "name": "<ТЧ>",
        "action": "update",
        "rows": [
          {
            "selector": {
              "rowNumber": 1,
              "expectedFields": {"<Колонка>": {"type": "Число", "value": "1"}}
            },
            "fields": {"<Колонка>": {"type": "Число", "value": "2"}}
          }
        ]
      }
    ]
  }
}
```

Preview не пишет. Он читает тот же документ, версию и флаги, полный снимок
шапки (представимые поля), полные строки запрошенных ТЧ и упорядоченный
цепочечный SHA-256 остальных ТЧ. Селекторы сверяются со снимком сразу.
Схема и сохранённый план в apply проверяются повторно; их несовместимость —
`409 conflict` без записи.

Apply:

1. При резервации до привязки ключа проверяются допуск, цель, права, живая схема и
   неизменяемый план; несовместимость — preflight `409 conflict`, операция
   остаётся `previewed`, idempotency-ключ не привязан. Это относится и к
   ранее выданному плану с явно запрошенной ТЧ, в которой есть колонка
   `AIR_*`. GET статуса и точный повтор завершённой операции возвращают
   сохранённую квитанцию без проверки текущей схемы.
2. В финальной транзакции в `Управляемом` режиме ставится явная
   `БлокировкаДанных`: для изменения/пометки/удаления — точная строка
   документа, для создания — таблица цели. В `Автоматическом`/смешанном
   режиме явная блокировка запрещена: служебная строка операции блокируется
   нативно, существующий документ — параметризованным `ДЛЯ ИЗМЕНЕНИЯ` до
   чтения объекта. Универсальной gap/area-гарантии нет, её не обещаем.
3. Под блокировкой документ перечитывается. Должны точно совпасть версия,
   флаги `Проведен`/`ПометкаУдаления`, снимок шапки, упорядоченные строки
   запрошенных ТЧ и хеши остальных ТЧ; иначе `409 conflict` без записи.
4. Применяются поля шапки и действия ТЧ: `append` добавляет строки,
   `update` меняет указанные строки по селектору, `replace` очищает ТЧ и
   записывает переданные строки (`rows:[]` — очистка). Затем выполняется
   ровно одна `Записать(РежимЗаписиДокумента.Запись)`; проведение,
   `ОбменДанными.Загрузка` и отключение обработчиков не выполняются.
5. Та же ссылка перечитывается до commit. Проверяются переданные значения
   шапки, флаги, число и порядок строк изменённых ТЧ (включая сохранность
   существующих строк при `append`), неизменность остальных ТЧ и отсутствие
   проведения/пометки у созданного документа. Для `update` проверяется
   идентифицирующая проекция: сохранённые `expectedFields` (колонки, которые
   также изменяются, сверяются по новому значению) плюс переданные колонки;
   прочие колонки строки обработчик может пересчитать, они не угадываются.
   Расхождение — `apply_failed` с откатом; после первой штатной записи отказ
   не выдаётся за успех и HTTP 500 возможен только при подтверждённом
   rollback.

Результат: `{target,reference,operation,requested,actual,computed}`.
`requested` — канонический запрос; `actual` — фактические значения
запрошенных полей шапки, флаги, версия, полные строки изменённых ТЧ и
счётчики/хеши неизменённых; `computed` — поля шапки, которые не
запрашивались, но были вычислены/заполнены обработчиками или платформой
(для нового документа — фактически заполненные, не пустые/нулевые).
Для `delete` результат содержит `reference` и `actual:{exists:false}`.
`resultValueHash` — SHA-256 сохранённого `result`; `audit.resultReference` —
точная ссылка. GET/status и точный replay терминального исхода читают
сохранённый результат без живой схемы и без проверки прав цели.

**Ограничения и конкурентность.** Preview показывает полные ожидаемые
строки запрошенных ТЧ, а результат — полные фактические строки изменённых
ТЧ; неизменённые ТЧ представлены числом строк и упорядоченным хешем.
Желаемые значения непереданных колонок не предсказываются. Полные снимки
набираются без произвольного лимита строк, с ранней проверкой существующего
`maxResponseBytes`; точный предел проверяется по фактическим байтам ответа.
Усечения нет. Превышение на preview — `413 response_limit_exceeded` до
создания записи операции. Превышение при сборке ответа apply возникает после
записи: транзакция откатывается, операция терминально `failed` с
`apply_failed`/500; если откат не подтверждён — `unknown`/500. Это не `413`
и не успех. Обработчики и подписки активны: если они меняют переданные
значения, порядок/состав строк, флаги или неизменяемую ТЧ, операция
отклоняется. Блокировки сериализуют только писателей, соблюдающих ту же
блокировку; другой писатель не исключается. Режим доступа к цели описан в
§2.2; сервис не читает условие разделения данных и не вводит отдельный guard.
`mark_deleted` и `delete` проведённого документа
отклоняются: первый — из-за документированной неявной отмены проведения,
второй — потому что физическое удаление может убрать движения. На одной dev
File-ИБ `8.3.27.2214` прямым HTTP подтверждены create и точный replay,
update количества и шапки, append, update только шапки, replace и stale
conflict; итоговая запись оставлена непроведённой и непомеченной, а
независимое чтение совпало по ссылке, дате/номеру, флагам и составу строк.
В отдельном прогоне подтверждены изменение шапки/строки, `mark_deleted` и `delete`
непроведённой депозитной заявки с независимым чтением. Empty replace
(`rows:[]`), несколько ТЧ одной операцией, другие документы, другие БД и
конкурентность не проверялись.
Пример — `Документ.СчетНаОплатуПоставщика`, ТЧ `Товары`; это не ограничение допуска.

#### 5.12.1. Снимок для `document.update` (прямой HTTP)

`GET /v1/edit/document/?target=…&reference=…` открывает **точно один**
существующий документ. `target` — полное имя `Документ.<Имя>` из метаданных,
`reference` — UUID ссылки этого типа (не представление и не навигационная
ссылка; имя цели URL-кодируется). Проверяются `Use`, допуск обычного сеанса
и применимость `document.update` к цели. При операторском допуске чтение и проверки прав
выполняются только в делегированном контексте. При этом GET не читает служебных записей, ничего
не записывает, не создаёт операцию и не выдаёт токен применения. Ответ `no-store`.

Ответ содержит `success`, `schemaVersion:1`, `target`, типизированную
`reference:{type,value}`, `valueEncoding:"typed-v1"`, `revision`, `flags`,
`header` и `tabularSections`. В шапке у каждого поля есть `name` и `access`:
`writable` с допустимыми `types` и текущим `snapshot`, `read-only` или
`unsupported` с `reason`. Ссылку и системные флаги возвращает конверт,
сырую `ВерсияДанных` GET не выдаёт. `writable` — поддержка вида поля и его
текущего значения, а не гарантия записи вопреки hooks, ограничениям
конфигурации или непредставимым данным других ТЧ. `snapshot` имеет форму
`{set:true,type,value}`, `{set:true,type,clear:true}` для пустой ссылки или
перечисления либо `{set:false}` для `Неопределено`. Это значения снимка,
не команды записи. У каждой ТЧ — `name`, `access`, `columns` и `rowCount`.

Для догрузки добавьте `section=<точное имя ТЧ>&revision=<из шапки>`;
`offset` — число пропущенных строк (по умолчанию 0), `limit` — от 1 до 100
(по умолчанию 50). Вместо шапки и списка ТЧ возвращается
`section:{name,rowCount,offset,limit,nextOffset,rows}`; `nextOffset:null`
означает конец. Строки `{rowNumber,fields}` упорядочены как в объекте;
`rowNumber` — позиция с единицы, не идентификатор. Частичная страница не
является полным набором для `replace`. Неподдерживаемая ТЧ получает `403`,
некорректный диапазон — `400`, превышение байтового лимита — `413` без
частичного ответа. Уменьшение `limit` не меняет лимиты последующей записи.

В `parameters` запроса `document.update` клиент может передать
`"expectedRevision":"<revision из GET>"`. Ревизия непрозрачна и относится
к точной ссылке, версии объекта и описанию его редактируемой схемы.
Некорректный формат — `400`; изменившееся или исчезнувшее состояние —
`409 conflict` при догрузке или **до выпуска токена** на preview. Откройте
объект заново, не используйте строки из разных ревизий. Без `expectedRevision`
действует прежний контракт. Проверка составляется на том же объекте, что
предусловие сохранённого плана; формат `document-v1`, `apply`, его CAS
под блокировкой, replay и аудит не меняются. GET не удерживает блокировку
между запросами и не выдаёт произвольные выборки или движения.

#### 5.12.2. Проведение и перепроведение: `document.post`

Отдельная операция для существующего документа, проведение которого
разрешено в его метаданных. Для `POST /v1/operations/preview/` используйте:

```json
{
  "schemaVersion": 1,
  "operationKind": "document.post",
  "parameters": {
    "target": "Документ.ПоступлениеНаРасчетныйСчет",
    "mode": "ordinary",
    "reference": {
      "type": "ДокументСсылка.ПоступлениеНаРасчетныйСчет",
      "value": "5491a637-491d-4778-9d0b-a1658533ea78"
    }
  }
}
```

`descriptorVersion` не передаётся (версия 1); дополнительные параметры,
реквизиты, табличные части и режим загрузки не принимаются. Сервис проверяет
права `Чтение`, `Изменение` и программное `Проведение`. При операторском
допуске эта проверка выполняется в делегированном контексте (§2).
Предпросмотр не записывает документ и не запускает обработчики проведения.
Статическое объявление `info.directHttp.documentPost` не подтверждает
допуск конкретной цели.

Неизменяемый план `document-post-v1` содержит `format`, `mode`, `target`,
`reference`, `precondition:{version,posted}` и `postconditions:{posted:true}`.
`version` — непрозрачная версия данных объекта; `posted` в предусловии может
быть `false` или `true`. Под блокировкой точной ссылки финал сверяет эти два
значения. При изменении или исчезновении цели после preview возвращается
`409 conflict`; нужен новый preview. Это не снимок зависимых регистров.

Один новый apply вызывает `Записать(РежимЗаписиДокумента.Проведение)` с
платформенным режимом проведения по умолчанию (неоперативным); сервис не
устанавливает `ОбменДанными.Загрузка`, не присваивает `Проведен` и не пишет
движения напрямую. Штатный обработчик конфигурации может изменить переданный
режим записи. Для уже проведённого документа `posted:true` подтверждает
состояние после вызова, но само по себе не доказывает повторный запуск
обработчика проведения или пересчёт движений. Сервис также не обещает
воспроизвести проверки формы, оценить движения на preview или откатить
внетранзакционные побочные эффекты прикладного кода.

Перед коммитом сервис перечитывает цель и подтверждает `Проведен = Истина`.
Результат: `{target,reference,posted:true}`. Повтор того же apply с тем же
ключом возвращает сохранённый результат без нового проведения; для ещё
одного перепроведения требуется отдельный preview.
Отмена проведения и пакетная операция по массиву ссылок не входят в контракт.
Для нескольких документов клиент выполняет отдельный preview/apply/status с
собственным ключом идемпотентности по каждому документу. Успешные операции не
откатываются при последующем отказе. Если важен эффект перепроведения,
сравнивайте движения независимо до и после, а не только `posted:true`.

#### 5.12.3. Совместная правка шапки и ТЧ элемента справочника (прямой HTTP)

`GET /v1/edit/catalog-element/?target=Справочник.<Имя>&reference=<uuid>`
открывает один существующий **элемент** (не группу); discovery —
`info.catalogElementEditEndpoint` и `info.directHttp.catalogElementEdit`.
Догрузка `section`, `revision`, `offset`, `limit`, снимки `typed-v1` и
лимиты такие же, как у документа. Флаги элемента — `isGroup:false` и
`markedForDeletion`, без `posted`. GET требует тот же допуск, что и изменение,
не создаёт операцию и ничего не записывает. Возможность доступна только в
подтверждённом управляемом режиме блокировок. Цель определяется по точным
метаданным, должна иметь ТЧ, применимую к элементу, и не может быть служебной.

В `POST /v1/operations/preview/` передайте `operationKind:"catalog.element.edit"`,
не указывая `descriptorVersion` (план `catalog-element-edit-v1`, версия 1).
В `parameters` обязательны точные `target`, типизированная `reference`,
`mode:"ordinary"` и `expectedRevision` из GET. Передайте частичные `fields`,
массив `tabularSections` или оба; пустое изменение не принимается. `fields`
принимает применимые `Код`, `Наименование` и прикладные реквизиты с поддерживаемыми
типами. Владелец, родитель, признаки группы/предопределённости и пометка
не меняются запросом. Групповые и служебные поля и ТЧ исключены.

Каждую ТЧ указывайте не более одного раза: `append` добавляет строки,
`replace` подменяет **весь** набор (включая явную очистку `rows:[]`), `update`
меняет выбранные строки по `{rowNumber,expectedFields}`. Позиция с единицы
не является постоянным идентификатором. Пропущенные ТЧ не меняются и
проверяются по количеству и снимку содержимого; если доказать сохранность
непустой ТЧ невозможно, сервис отклоняет изменение, а не игнорирует её.

Изменение после открытия даёт `409 conflict` до выпуска токена;
изменение после preview — конфликт при `apply`, до прикладной записи.
После проверки CAS под блокировкой точной ссылки шапка и строки меняются
одной штатной `Записать()` в транзакции с перечитыванием, проверкой результата
и сохранением квитанции. При исключении проверяется исход отката; неизвестный
исход не объявляется отсутствием записи. Формы status и точного повтора
сохранённого результата прежние; существующие операции элемента/группы и строк
не заменяются. Обычные обработчики остаются активны; внешние эффекты
обработчиков не покрываются транзакцией. Этот вид доступен только через прямой HTTP.

### 5.13. Движения регистра накопления: `accumulation_register.set.append`/`replace` (прямой HTTP)

Два вида меняют **все движения одного точного регистратора** в
одном регистре накопления обычной записью набора. Это не проведение
документа, не запись документа и не групповое изменение других регистров.
В `info.operations`/`admission.operations` их нет;
объявление — `directHttp.accumulationRegisterSets` (§4), серверный допуск
структурный и повторяется на каждом preview/apply.

Общее:

- `target` — точное `РегистрНакопления.<Имя>` из метаданных подключённой ИБ,
  не `AIR_*`. Поддержаны оборотные (`turnovers`) и балансовые (`balances`)
  регистры; другой вид — `403 operation_not_allowed`. Область — точная
  ссылка регистратора из фактического типа стандартного реквизита
  `Регистратор`; составной тип, содержащий не документ, не адресуется.
  `Регистратор` входит только в адрес и в снимок состояния, не в `fields`.
- `parameters.mode` обязателен и принимается только точным литералом
  `"ordinary"`. Режим загрузки и автосоздание документа не включаются.
- `registrar` — объект ровно `{type,value}`: `type` — точный
  `ДокументСсылка.<Имя>` из набора типов регистратора, `value` — канонический
  UUID существующей ненулевой ссылки. На preview и в финале проверяются
  права `Чтение` на тип регистратора и доступность объекта; потеря
  прав/доступа не трактуется как пустота. Документ не записывается и не
  проводится, право его изменения/проведения не требуется.
- `expectedRecords` **обязателен** для обеих операций. Это полный снимок
  текущей области точного регистратора, а не частичный предикат и не
  «только изменяемые строки». Для пустой области — строго `[]`. Каждый
  элемент: `{lineNumber,fields}`, где `lineNumber` — фактический
  положительный целый `НомерСтроки`, прочитанный клиентом. Пропуск,
  `lineNumber` в `records`, повтор номера, лишнее/алиасное поле — `400
  invalid_parameter`. Сверка с живой областью точная (номера строк и все
  поля); расхождение — `409 conflict` до записи. Это одновременно защита
  от уже чужой/изменившейся строки и stale CAS.
- `fields` — полный typed-v1 payload: `Период` (дата-время, без округления
  периода), `Активность` (булево), все измерения, ресурсы и прикладные
  реквизиты по фактической схеме. Пропуск поля не означает очистку:
  `fields` должен явно содержать весь набор. `НомерСтроки` и `Регистратор`
  в `fields` не принимаются. Для оборотного регистра `ВидДвижения`
  отсутствует; его передача — `400`. Для балансового регистра
  `ВидДвижения` обязателен и кодируется локальным typed-v1:
  `{"type":"ВидДвиженияНакопления","value":"Приход"}` или `"Расход"`;
  это системное перечисление платформы, а не перечисление метаданных.
- `records` — массив ровно `{fields}` без `lineNumber`. Для `append` — от
  1 до 100, для `replace` — от 0 до 100; пустой `replace` очищает только
  строки области этого регистратора. Больше 100 — `413 request_too_large`.
  Итоговая область после операции тоже не более 100: `append`,
  увеличивающий область сверх предела, отклоняется на preview (`413`), а не
  усекается.
- Права: `Чтение` и `Изменение` регистра на preview, под резервацией новой
  мутации и повторно в финале; `Чтение` типа регистратора и доступность
  объекта. Отдельных прав `Добавление`/`Удаление` у регистра накопления
  нет.

Смысл видов:

- `append` — добавить переданные строки к существующим. Старые строки и их
  фактические `НомерСтроки` не меняются; новые номера назначает платформа.
  Совпадение входной позиции с номером не обещается; после записи
  сравнивается мультимножество payload новых строк с учётом кратности и
  всех полей. Одинаковые значения измерений/ресурсов допустимы.
- `replace` — заменить всю область точного регистратора переданным полным
  набором. `НомерСтроки` не является стабильной identity: после записи
  сравнивается мультимножество всех полей, включая `Активность`,
  `ВидДвижения` и кратность; фактические новые номера возвращаются.

План preview: `format:"accumulation-register-set-v1"`, `mode:"ordinary"`,
`valueEncoding:"typed-v1"`, `target`, `registerKind`, `registrar`, `schema`
(`lineNumber:"read-only-positive-integer"`, поля `{name,role,types}` и
`registrarTypes`), `filter:{Регистратор:{type,value}}`,
`filterFields:["Регистратор"]`,
`precondition:{count, registrarState:{version,posted,markedForDeletion},
records:[{lineNumber,fields}]}`, `requested:{expectedRecords,records}`,
`changes:{operation,records}`, `postconditions:{count,operation,retained,
desired}`. `precondition`/`retained` — снимки с `set:true`;
`requested`/`changes`/`desired` — typed-v1 без `set`; `expectedRecords`
в `requested` — без `set`, как во входе. Для `append` `retained` — старые
полные строки по фактическим номерам, `desired` — новые payload без
номеров; для `replace` `retained:[]`, `desired` — полный желаемый payload.
План неизменяем; `precondition` — ровно наблюдённая область и состояние
регистратора. `schema.fields[].types` содержит канонические `kind`, `tag`,
квалификаторы (`length`/`allowedLength`, `digits`/`fractionDigits`/
`allowedSign`, `dateFractions`, `values` для `movementKind`) и
`metadataName`/`referenceType` для ссылок и перечислений;
`schema.registrarTypes` — допустимые типы регистратора. Локализованных
`presentation`/`synonym` в схеме нет. Apply сравнивает эту проекцию с живой
схемой до привязки ключа: несовместимая схема — `409 conflict`, операция
остаётся `previewed`.

Preview не пишет. До первого чтения области создаётся native-набор
`РегистрыНакопления[Имя].СоздатьНаборЗаписей()`, в него устанавливается
`Отбор.Регистратор.Установить(Регистратор, Истина)`, затем перебираются
фактические `.Имя`/`.Значение`/`.Использование`: `Регистратор` должен быть
активен и точно совпасть typed-v1, любой другой активный business-отбор
отклоняется. Область читается строгим ограниченным параметризованным
запросом `ВЫБРАТЬ ПЕРВЫЕ 101` без `РАЗРЕШЕННЫЕ` по `Регистратор`,
`НомерСтроки`, `Период`, `Активность`, `ВидДвижения` (если остатки),
измерениям, ресурсам и реквизитам. Каждая прочитанная строка обязана точно
совпасть с адресом по регистратору и полностью представляться typed-v1;
неустановленный или непредставимый фактический снимок — отказ. Больше 100
строк области — `413 response_limit_exceeded` на preview; на apply —
`409 conflict`. `Набор.Прочитать()` не используется: источником области
является ограниченный запрос, а не неограниченное чтение набора. Публичные
helper-ы БСП для разницы набора не применяются.

Apply:

1. До резервации проверяются допуск, владелец, пригодность цели, живая
   схема, сохранённый план и фильтр; несовместимость — preflight `409
   conflict`, операция остаётся `previewed`, idempotency-ключ не
   привязывается.
2. В финальной транзакции в `Управляемом` режиме ставится исключительная
   явная `БлокировкаДанных` на пространство набора записей
   `РегистрНакопления.<Имя>.НаборЗаписей` с
   `УстановитьЗначение("Регистратор", ссылка)`; это фактическое пространство
   платформы для движений РН, а не таблица регистра. В
   `Автоматическом`/смешанном режиме явная блокировка запрещена; само
   CAS-чтение области выполняется `ВЫБРАТЬ ПЕРВЫЕ 101` по всей проекции
   `ДЛЯ ИЗМЕНЕНИЯ`, но универсальной gap/area-гарантии для пустого
   диапазона нет.
3. Под транзакцией заново читается регистратор: `ВерсияДанных`, `Проведен`,
   `ПометкаУдаления` должны точно совпасть с `precondition.registrarState`.
   Затем область должна точно совпасть с `expectedRecords`/
   `precondition.records`; иначе `409 conflict` без записи.
4. В тот же native-набор добавляются строки; для каждой назначенной строки
   все поля и `Регистратор` сверяются с планом typed-v1, активный отбор
   проверяется повторно. Выполняется ровно одна операция
   `Набор.Записать(Ложь)` для `append` или `Набор.Записать(Истина)` для
   `replace`; `ОбменДанными.Загрузка` не выставляется, обработчики,
   подписки и обычные права активны. Документ-регистратор не пишется, не
   помечается и не проводится.
5. Область перечитывается и сверяется: для `append` — старые строки по
   фактическим номерам плюс мультимножество новых payload; для `replace` —
   мультимножество всех полей. Регистратор перечитывается и его
   `version/posted/markedForDeletion` должны остаться прежними. Это
   происходит до commit. После первой штатной записи расхождение/ошибка не
   выдаётся за успех: HTTP 500 `apply_failed` и terminal `failed` возможны
   только при подтверждённом rollback; иначе lifecycle оставляет
   `unknown`/`outcome_unknown`.

Результат: `{target,registerKind,registrar,count,records:[{lineNumber,
fields}]}` — фактически перечитанная вся область после записи, канонический
порядок по фактическим `lineNumber`, `fields` — полные снимки с
`set:true`. Для пустого `replace` — `count:0`, `records:[]`.
`resultValueHash` — SHA-256 сохранённого результата; `audit.resultReference`
всегда `null`. GET/status и точный replay терминального исхода читают
сохранённый результат без живой схемы и без проверки прав цели; сохранённые
`НомерСтроки` не пересчитываются.

**Конкурентность и граница гарантии.** В `Управляемом` режиме область
защищена исключительной явной блокировкой по регистратору. В файловом
варианте автоматическая блокировка блокирует таблицы, а транзакция
Serializable; в клиент-серверном `Автоматическом` режиме уровень изоляции
зависит от СУБД. Финальное CAS-чтение `ВЫБРАТЬ ПЕРВЫЕ 101` по всей
проекции `ДЛЯ ИЗМЕНЕНИЯ` блокирует прочитанные строки, но не доказывает
gap/area lock; конкурентная вставка между CAS и `Записать(Истина)` может
быть не видна повторному чтению и всё же попасть под замещение.
Postcondition доказывает только видимую карту и состояние регистратора, не
отсутствие такого фантома. Режим доступа к цели описан в §2.2; сервис не
читает условие разделения данных, не вводит отдельный guard и не
доказывает полную видимость строк. Универсальная сериализация,
переносимость между областями сеанса и обещание отсутствия бизнес-эффектов
подписок не даются. Блокировки не исключают писателя, не соблюдающего ту же
блокировку.

**Граница нативной проверки.** Проверен локальный кандидат на тестовой
файловой ИБ `8.3.27.2214` после проверки конфигурации, применимости и активации.
В оборотном `ВыработкаМатериалов` по одному собственному `ОперацияБух`
подтверждены пустая исходная область, preview без записи, append к пустому
и непустому набору, точный replay, stale replace и несовпадение ожидаемого
состава на preview (`409` без записи), replace количества и пустой replace.
Независимое чтение подтвердило фактические номера и поля строк, сохранение
документа и нулевые счётчики 216 других его регистров до и после цикла.
Внешний контроль имел пустую область выбранного регистра и две неизменные
наблюдаемые бухгалтерские записи; сохранность непустого соседнего набора
движений выбранного регистра и непустого иного набора своего регистратора
не доказана. Не подтверждены остатки, иные регистры/СУБД, RLS в ограниченном
сеансе и межсеансовая конкурентность. Подписки не отключались; это не
гарантирует отсутствия всех их побочных эффектов.

Пример preview добавления одной строки (синтетический):

```json
{
  "schemaVersion": 1,
  "operationKind": "accumulation_register.set.append",
  "parameters": {
    "mode": "ordinary",
    "target": "РегистрНакопления.<Имя>",
    "registrar": {
      "type": "ДокументСсылка.<Имя>",
      "value": "<uuid>"
    },
    "expectedRecords": [],
    "records": [
      {
        "fields": {
          "Период": {"type": "Дата", "value": "YYYY-MM-DDTHH:MM:SS"},
          "Активность": {"type": "Булево", "value": true},
          "<Измерение>": {"type": "<тег>", "value": "<значение>"},
          "<Ресурс>": {"type": "Число", "value": "1"}
        }
      }
    ]
  }
}
```

Для балансового регистра в `fields` добавляется
`"ВидДвижения": {"type": "ВидДвиженияНакопления", "value": "Приход"}`.

### 5.14. Проводки регистра бухгалтерии: `accounting_register.set.append`/`replace` (прямой HTTP)

Два вида меняют **все проводки одного точного регистратора** в
одном регистре бухгалтерии с корреспонденцией обычной записью набора. Это не
проведение и не запись документа, не изменение других регистров и не
групповая обработка. В `info.operations`/`admission.operations` их нет; объявление — `directHttp.accountingRegisterSets`,
серверный допуск структурный и повторяется на каждом preview/apply.

**Граница v1.** Поддержаны только регистры с `Корреспонденция=Истина` и
двумя непустыми балансовыми счетами из присоединённого плана счетов.
Регистр без присоединённого плана видов характеристик
(`ПланСчетов.ВидыСубконто = Неопределено`) или с
`МаксКоличествоСубконто = 0` не поддерживается: физической таблицы
`<Регистр>.Субконто` в таком контуре нет, и пустой состав не изображается.
Вид субконто — точная ссылка
`ПланВидовХарактеристикСсылка.<Имя ПВХ>` из `ПланСчетов.ВидыСубконто`, а не
объединение типов значений этого ПВХ. Признак учёта субконто объявлен только
у ресурсов: у измерения он не читается (в схеме `null`), у ресурса
отсутствие связи допустимо (`subkontoAccountingFlag: null`), а объявленная
связь обязана входить в `ПризнакиУчетаСубконто`. Забалансовые, помеченные
счета и счета другого плана отклоняются. Прикладные реквизиты плана счетов
не читаются и не подменяют штатные проверки платформы и правила
конфигурации. Вид счёта (активный/пассивный/активно-пассивный) сам по себе
сторону не запрещает.
Межотчётные проводки (`УточнениеПериода <> 0`), безкорреспондентные
регистры и односторонние записи вне v1. Имена регистра, плана счетов, ПВХ,
счетов и видов в продуктовом коде отсутствуют. Поля `СчетДт`/`СчетКт`
строятся из стороны, точного типа плана и роли; стандартный реквизит `Счет`
не читается (у корреспонденции платформа использует `СчетДт`/`СчетКт`).
В `standardAttributes` metadata GET динамические `ExtDimension*`-поля
описываются безопасно, без типов при недоступности их динамического типа;
legacy-объекты и их схема не меняются.

`target` — точное `РегистрБухгалтерии.<Имя>` из метаданных подключённой ИБ,
не `AIR_*`. `parameters.mode` — только точный литерал `"ordinary"`.
`registrar` — ровно `{type,value}`: `type` — точный
`ДокументСсылка.<Имя>` из набора типов стандартного реквизита
`Регистратор`, `value` — канонический UUID существующей ненулевой ссылки.
Документ не записывается и не проводится; право его изменения/проведения не
требуется и не проверяется.

**Строка.** `records[i]` содержит только:

```json
{
  "fields": {
    "Период": {"type": "Дата", "value": "YYYY-MM-DDTHH:MM:SS"},
    "Активность": {"type": "Булево", "value": true},
    "СчетДт": {"type": "ПланСчетовСсылка.<План>", "value": "<uuid>"},
    "СчетКт": {"type": "ПланСчетовСсылка.<План>", "value": "<uuid>"},
    "<БалансовоеИзмерение>": {"type": "<тег>", "value": "<значение>"},
    "<БалансовыйРесурс>": {"type": "Число", "value": "1"},
    "<Реквизит>": {"type": "<тег>", "value": "<значение>"}
  },
  "subkontoDebit": [
    {"kind": {"type": "ПланВидовХарактеристикСсылка.<ПВХ>", "value": "<uuid>"},
     "value": {"type": "<тег>", "value": "<значение>"}}
  ],
  "subkontoCredit": []
}
```

`fields` содержит **только применимые** скалярные поля: `Период`,
`Активность`, `СчетДт`, `СчетКт`, балансовые измерения/ресурсы (одно имя) и
прикладные реквизиты. Небалансовое измерение/ресурс имеет раздельные
`ИмяДт`/`ИмяКт`; поле стороны применимо только при соответствующем признаке
учёта на реальном счёте этой стороны. Неприменимое поле в запросе
запрещено, а в физической таблице обязано быть SQL NULL; отсутствие
применимого поля — `400`, а не значение по умолчанию. `Регистратор`,
`НомерСтроки` и `УточнениеПериода` в `fields` не принимаются. `СчетДт` и
`СчетКт` — две непустые балансовые ссылки; `clear` для них не допускается.

`subkontoDebit`/`subkontoCredit` обязательны для каждой строки. Для счёта
стороны это полный список **всех** настроенных на нём видов субконто с
непустыми значениями; `[]` допускается только если у счёта нет видов.
Вид адресуется точной типизированной ссылкой `ПланВидовХарактеристикСсылка`,
а не позицией, кодом, текстом или `СубконтоДт1`; значение проверяется по
`ТипЗначения` этого вида и его квалификаторам, существование ссылки — без
автосоздания. Дубликаты видов, вид не с этого счёта/стороны, лишний или
пропущенный вид, `clear` и превышение `МаксимальноеКоличествоСубконто`
отклоняются. Признаки `ТолькоОбороты`, `Суммовой`, `Валютный`,
`Количественный` не перечисляются в коде: признаки учёта субконто
перечисляются из `ПланСчетов.ПризнакиУчетаСубконто` и входят в схему как
`subkontoAccountingFlags` и `accounts[].subkonto[].flags`; `ТолькоОбороты`
описывается отдельным полем. Флаги не удаляют вид автоматически и не
требуют ненулевого ресурса; нечитаемый или небулев флаг — отказ.

**expectedRecords.** Обязателен для `append` и `replace`; `[]` — только для
пустой области. Элемент повторяет `records` и дополнительно содержит
фактический `lineNumber` и, если у регистра есть `ДлинаУточненияПериода`,
`periodAdjustment: 0`. В этой версии допускается только фактический ноль;
передавать `lineNumber`/`periodAdjustment` в `records` нельзя. Значения —
канонический снимок `set:true` либо его нормализованная typed-v1 копия без
`set`; `set:false`, `clear:false`, одновременные `clear` и `value`,
неизвестные ключи и иная неканоническая форма отклоняются так же строго и
при prebinding, и в финале. Сверка с живой областью точная (номера, поля,
субконто, уточнение); расхождение — `409 conflict` до записи.

При ошибке разбора параметров проводки preview может вернуть
`details.path` — безопасный путь `records[i]`/`expectedRecords[i]` с
положительным индексом, `fields.<имя метаданного>` или
`subkontoDebit|subkontoCredit[i].kind|value`; ссылки, UUID и сырой текст
платформы в него не попадают. Для остальных ошибок `details` остаётся
пустым, как раньше.

`records` — `append` 1..100, `replace` 0..100; итоговая область тоже не
более 100. `append` сохраняет старые строки и их номера, новые номера
назначает платформа. `replace` заменяет область целиком; равенство
мультимножеств проверяется по всем полям и субконто, стабильность номеров и
входного порядка не обещается. Пустой `replace` очищает только строки этого
регистратора. Права: `Чтение`/`Изменение` регистра, `Чтение` типа
регистратора, `Чтение` плана счетов и плана видов характеристик; документ не
пишется.

План preview: `format:"accounting-register-set-v1"`, `mode:"ordinary"`,
`valueEncoding:"typed-v1"`, `target`, `correspondence:true`,
`chartOfAccounts`, `subkontoPlan`, `maxSubkonto`, `registrar`, `schema`,
`filter:{Регистратор:{type,value}}`, `filterFields:["Регистратор"]`,
`precondition:{count,registrarState:{version,posted,markedForDeletion},
records}`, `requested:{expectedRecords,records}`,
`changes:{operation,records}` и
`postconditions:{count,operation,retained,desired}`.
`precondition`/`retained` — снимки с `set:true`; `requested`/`changes`/
`desired` — typed-v1 без `set`. Публичное `precondition` содержит только
`{count,registrarState,records}`; `filter`/`filterFields`/`registrar`
остаются приватной формой сохранённого предусловия. `schema` содержит
`correspondence`, `chartOfAccounts`, `subkontoPlan`, `maxSubkonto`,
`periodAdjustmentLength`, `registrarTypes` (точный набор типов стандартного
реквизита `Регистратор` как `{tag,referenceType,metadataName}`),
`accountingFlags`, `subkontoAccountingFlags`, `lineNumber`,
`periodAdjustment`, `fields` и `accounts`. `schema.fields` содержит
`{name,role,balance,side,accountingFlag,subkontoAccountingFlag,types}`;
имена флагов берутся из `ПланСчетов.ПризнакиУчета` и
`ПланСчетов.ПризнакиУчетаСубконто`. `schema.accounts` — живая проекция
уникальных счетов и их видов субконто из **всех** ожидаемых и новых строк:
`{reference,markedForDeletion,offBalance,flags,subkonto}`,
где `flags` содержит все признаки учёта счёта, а элементы `subkonto` —
`{kind,turnoversOnly,flags,types}` со всеми признаками учёта субконто и
типами значений вида. Локализованных `presentation`/`synonym` в схеме нет.

Preview не пишет. До первого чтения области создаётся native-набор
`РегистрыБухгалтерии[Имя].СоздатьНаборЗаписей()`, в него устанавливается
`Отбор.Регистратор.Установить(Регистратор, Истина)`, и проверяется
фактический отбор: `Регистратор` активен и точно совпал, других активных
полей нет. Основная область читается строгим параметризованным запросом
`ВЫБРАТЬ ПЕРВЫЕ 101` без `РАЗРЕШЕННЫЕ` по `Регистратор`, `НомерСтроки`,
`Период`, `Активность`, `СчетДт`, `СчетКт`, `УточнениеПериода` (если есть),
измерениям, ресурсам и реквизитам. Субконто читаются отдельным ограниченным
запросом к **физической** таблице `<Регистр>.Субконто` по тем же
регистратору/периоду/номеру/уточнению с полями `ВидДвижения`, `Вид`,
`Значение`; сторона определяется системным `ВидДвиженияБухгалтерии`, а не
локализованным представлением. Каждая строка обязана полностью
представляться typed-v1: неприменимое поле — SQL NULL, применимое —
установленное непустое значение, фактическое значение субконто — непустое
(`clear`/пустая ссылка отклоняются), фактическое `УточнениеПериода` — 0;
иначе сохранённый снимок непредставим и операция отклоняется (включая
очистку). Больше 100
строк или больше `2*maxSubkonto*100` аналитических строк —
`413 response_limit_exceeded` на preview и `409 conflict` на apply.
`Набор.Прочитать()` и виртуальные таблицы для CAS не используются.

Apply в финальной транзакции: проверяются неизменяемый план, живая схема и
проекция счетов/видов; в `Управляемом` режиме ставится исключительная явная
блокировка пространства `РегистрБухгалтерии.<Имя>.НаборЗаписей` с
`Регистратор`, а читаемые счета и виды субконто блокируются разделяемо в
стабильном порядке. Уже под блокировкой проекция счетов и видов из всех
ожидаемых и новых строк пересчитывается заново; расхождение с сохранённой
схемой — `409` до записи. В `Автоматическом`/смешанном режиме явная блокировка
запрещена; CAS-чтение области идёт `ДЛЯ ИЗМЕНЕНИЯ`, универсальной
gap/area-гарантии нет. Регистратор (`version/posted/markedForDeletion`) и
область повторно сверяются с `expectedRecords`; расхождение — `409` без
записи. Строки добавляются в порядке: счета, скалярные поля, затем
`СубконтоДт.Вставить`/`СубконтоКт.Вставить`; перед записью у каждой
назначенной строки проверяются `Период`, `Активность`, все применимые поля и
каждая пара вид/значение субконто без лишних элементов. Выполняется ровно
одна операция `Набор.Записать(Ложь)` для
`append` или `Набор.Записать(Истина)` для `replace`/очистки.
`ОбменДанными.Загрузка` не выставляется; обработчики, подписки и права
активны; документ-регистратор не пишется, не помечается и не проводится.
Обе таблицы и состояние регистратора перечитываются до commit; неожиданная
нормализация, отсутствующая проводка/субконто или расхождение — не успех.

Результат:
`{target,chartOfAccounts,correspondence:true,registrar,count,records}`;
`records[i]` — `{lineNumber,fields,subkontoDebit,subkontoCredit,
periodAdjustment}` с `set:true` в значениях и фактическими номерами.
`resultValueHash` — SHA-256 сохранённого результата; `audit.resultReference`
всегда `null`. GET/status и точный replay терминального исхода читают
сохранённый результат без живой схемы и прав цели. Счётчики, счета и виды
не пересчитываются.

**Граница нативной проверки.** Для одного собственного регистратора проверены
append, замена суммы и пустой replace. В первом прогоне после пустого replace
наблюдались оставшиеся строки аналитики (`0/3`), причина не установлена.
В отдельном цикле другого кандидата новый регистратор вернулся к `0/0`; этот
результат не объясняет `0/3`. Исходный сбой платформы не воспроизведён. Не подтверждены непустые side-ресурсы и налоговые
признаки, счета с субсчетами, сложные/пустые субконто, RLS ограниченного
пользователя, многосеансовый CAS, другие конфигурации/СУБД и
клиент-серверный автоматический режим. Обычная запись не гарантирует
отсутствия побочных эффектов обработчиков и подписок.

### 5.15. План видов характеристик: создание и цикл элемента (прямой HTTP)

Этот срез не вводит новых маршрутов: используются те же
`/v1/operations/preview/`, `/apply/` и `GET /{operationId}/`. Тип значения
характеристики — **описание типа** (`ТипЗначения`), а не ссылка на
экземпляр организации. Значение для `СправочникСсылка.Организации` — это тег
`"СправочникСсылка.Организации"`, а не UUID организации.

**Создание (`object.create`, descriptor 1).** Цель — точный
`ПланВидовХарактеристик.<Имя>` из метаданных ИБ, `objectKind: "element"`.
`fields` содержит `Наименование`, обязательный `ТипЗначения` — непустой
массив 1..64 канонических тегов из
`metadata.description.object.typeDescription.valueTypes`, и при необходимости
прикладные реквизиты. Тег вне `Мета.Тип` даёт `400 invalid_parameter`;
создание использует прежний legacy-конструктор `ОписаниеТипов` с
квалификаторами **по умолчанию**, без наследования квалификаторов из
метаданных. Точное членство тегов проверяется по live `Мета.Тип` отдельно;
если defaults не помещаются в ограничения метаданных (например, строке
метаданных задана длина), это `403 operation_not_allowed`, а не молчаливое
изменение описания. Ограничения метаданных видны отдельно в `valueType`.
Сохранённый старый план хранит только теги: если он больше не совместим с
живыми `Мета.Тип`/defaults, apply возвращает `409 conflict`, а не молча
пересобирает описание.
Параметр `mode` для `object.update`/`mark_deleted`/`delete` не принимается:
`ordinary` неявный. Для `object.create` ПВХ используется прежняя форма без
`mode`; `mode` остаётся opt-in только для элемента точного справочника.
Например:

```json
{
  "schemaVersion": 1,
  "operationKind": "object.create",
  "parameters": {
    "target": "ПланВидовХарактеристик.ОбъектыАдресацииЗадач",
    "objectKind": "element",
    "fields": {
      "Наименование": "AIDW-<метка>",
      "ТипЗначения": ["СправочникСсылка.Организации"]
    }
  }
}
```

**Обновление (`object.update`, descriptor 1).** `parameters`:
`{target, reference:{type:"ПланВидовХарактеристикСсылка.<Имя>", value:"<uuid>"},
fields:{...}}`. `reference` — точный UUID элемента этого же плана, не
представление и не ссылка другого типа; группы отклоняются.
`fields` непусты и поддерживают `Наименование` (обычная строка) и **собственные
прикладные реквизиты** плана с типами `Строка`, `Число`, `Булево` и точной
ссылкой `СправочникСсылка`/`ДокументСсылка`/`ПланВидовХарактеристикСсылка` в
кодировке `typed-v1` §5.4. `ТипЗначения` при update запрещён:
описание типа задаётся при создании и сохраняется; `Код`, `Родитель`, группы,
табличные части и `load` в этот срез не входят.

```json
{
  "schemaVersion": 1,
  "operationKind": "object.update",
  "parameters": {
    "target": "ПланВидовХарактеристик.ОбъектыАдресацииЗадач",
    "reference": {
      "type": "ПланВидовХарактеристикСсылка.ОбъектыАдресацииЗадач",
      "value": "<uuid>"
    },
    "fields": {"Наименование": "AIDW-<новая метка>"}
  }
}
```

План `characteristic-type-v1` фиксирует точную цель, `reference` и состояние:
`Наименование`, полное описание `ТипЗначения` с квалификаторами,
`ЭтоГруппа`/`ПометкаУдаления` и снимки изменяемых реквизитов. Apply
перечитывает объект под транзакцией и сравнивает **полное** описание типа,
включая длину строки, разрядность числа, части даты и допустимую длину
двоичных данных; расхождение — `409 conflict` без записи. Если фактическую
форму описания нельзя представить (например, определяемый тип), операция
получает явный `403 operation_not_allowed`, а не сравнение только по именам
типов. После одной обычной `Объект.Записать()` объект перечитывается;
несовпадение типа или изменённых полей — не успех.

В `Управляемом` режиме блокируется точная строка элемента ПВХ; в
`Автоматическом`/смешанном сначала блокируется служебная строка операции,
затем — параметризованный `ДЛЯ ИЗМЕНЕНИЯ` по точной типизированной ссылке.
Универсальной gap-гарантии нет; это то же ограничение, что у листовых
операций.

**Пометка (`object.mark_deleted`).** `parameters`:
`{target, reference}`. Уже помеченный элемент — `409 conflict`; пометка
ставится одним штатным
`УстановитьПометкуУдаления(Истина, Ложь)`, без каскада и обхода ссылок.
Результат — `{target,reference,state}` с `state.ПометкаУдаления:true`;
описание типа сохраняется.

**Прямое удаление (`object.delete`).** `parameters`: `{target, reference}`.
Пометка не требуется и не снимается (удаление без снятия пометки): можно
удалить и уже помеченный свой элемент. Как и для справочников, сервис не проверяет предопределённость,
детей и входящие ссылки: удаляет один штатный `Объект.Удалить()`, который не
проверяет целостность и может оставить ссылки. Отсутствие подтверждается
выборкой по точной ссылке; результат — `{target,reference,exists:false}`.

**Допуск и совместимость.** Новые виды `object.update`/`mark_deleted`/`delete`
не входят в `info.operations`/`admission.operations` и объявлены в
`info.directHttp.characteristicTypes`; серверный допуск структурный по
точному имени ПВХ. `object.create` для ПВХ остаётся в прежнем descriptor 1,
поэтому старые планы создания и их формат не переписаны; его результат —
legacy `{target,reference,objectKind}`. `object.update`/`mark_deleted`
возвращают `{target,reference,state}`, `object.delete` —
`{target,reference,exists:false}`. Права:
create — добавление и чтение; update/mark — изменение и чтение; delete —
удаление и чтение. Каждый preview/apply проверяет права и неизменяемый план;
apply связан с preview, идемпотентен, пишет status/audit и не повторяется
автоматически. Ограничения среза: только элемент (не группа), только
`ordinary`, без изменения типа существующей характеристики, без ТЧ и без
`ОбменДанными.Загрузка`.

**Граница проверки.** Нативно подтверждено на локальном кандидате в тестовой
файловой ИБ `8.3.27.2214`: импорт/проверка/применимость/активация CFE,
создание нового вида `ОбъектыАдресацииЗадач` с описанием типа
`СправочникСсылка.Организации`, точный повтор, переименование, отказ при
устаревшем плане, пометка и прямое удаление. Независимый read-back реального
описания типа подтвердил единственный тип ссылки после изменения и пометки;
после удаления цель отсутствует; дополнительный прогон подтвердил
`Предопределенный=false` и отсутствие записи после preview. Предопределённые
виды не были целями. Другие ПВХ, квалификаторы примитивных типов в native,
другие СУБД и режимы блокировок, отдельный неполноправный сеанс не проверялись.
Это результат конкретного локального кандидата, а не проверка релизного CFE.

### 5.16. План счетов: непредопределённый счёт (`account-v1`, прямой HTTP)

Срез не вводит новых маршрутов: используются те же
`/v1/operations/preview/`, `/apply/` и `GET /{operationId}/`. Цель — точный
`ПланСчетов.<Имя>` из метаданных подключённой ИБ; не-план счетов, `AIR_*` и
неточное имя отклоняются. Виды — `object.create`, `object.update`,
`object.mark_deleted`, `object.delete`, descriptor 1. В
`info.operations`/`admission.operations` они не входят и объявлены в `info.directHttp.accounts`; серверный допуск структурный.
`descriptorVersion` в корне preview не передаётся: descriptor 1 неявный,
явная 1 отклоняется, а 2 к счёту не применяется.

**Создание (`object.create`).** `parameters` содержит только `target` и
`fields`; `fields` — ровно `Код`, `Наименование`, `Вид`:

```json
{
  "schemaVersion": 1,
  "operationKind": "object.create",
  "parameters": {
    "target": "ПланСчетов.Хозрасчетный",
    "fields": {
      "Код": "099",
      "Наименование": "AIDW-<метка>",
      "Вид": "АктивноПассивный"
    }
  }
}
```

`Вид` принимается именем значения системного перечисления `ВидСчета`
(в русской ИБ — `Активный`, `Пассивный`, `АктивноПассивный`; также
принимаются XML-имена `Active`, `Passive`, `ActivePassive`) или объектом
`{"type":"ВидСчета","value":"..."}`. `Код` обязателен и
проверяется по **фактической** `МаскаКода`/`ДлинаКода` метаданных: символ
`@` — позиция заглавной буквы или цифры, остальные символы маски —
разделители; полное заполнение маски не требуется, поэтому допустимы
короткие коды и частично заполненные группы, например `01`, `01.К`,
`08.01.1`. Пробелы и строчные буквы в коде не принимаются: план должен
содержать тот код, который будет прочитан после записи. Маска с
неподдерживаемыми специальными символами (`!`, `9`, `#`, `N`, `U`, `X`,
`^`, `h`) без экранирования `\` даёт явный `403 operation_not_allowed`,
а не догадку; экранированный символ — литеральный разделитель. Свободный код обязателен; занятый код — `409 conflict` независимо от
`КонтрольУникальности` метаданных (свойство публикуется как справочное);
проверка повторяется под финальной блокировкой. Сервер не назначает код, не заполняет родителя,
аналитику, признаки учёта, ТЧ и не включает режим загрузки. После одной
штатной `Записать()` счёт перечитывается: код, имя, вид, `ПометкаУдаления =
false`, `Предопределенный = false` и пустой `Родитель` подтверждаются
полями.

**Обновление (`object.update`).** `parameters`:
`{target, reference:{type:"ПланСчетовСсылка.<Имя>",value:"<uuid>"},
fields:{Наименование:"..."}}`. Допускается только `Наименование`; `Код`,
`Вид`, `Родитель`, группы, аналитика, флаги, ТЧ и `mode` отклоняются.
`reference` — точная типизированная ссылка этого же плана; предопределённый
или помеченный счёт отклоняется. После записи имя должно совпасть, а код и
вид — сохраниться.

**Пометка (`object.mark_deleted`).** `parameters`: `{target, reference}`.
Уже помеченный или предопределённый счёт — отказ. Пометка ставится одним
`УстановитьПометкуУдаления(Истина, Ложь)`, без каскада; код и вид
сохраняются.

**Прямое удаление (`object.delete`).** `parameters`: `{target, reference}`;
пометка не требуется и не снимается. Пользователь явно выбрал удаление
только конечного счёта: штатный `ПланСчетовОбъект.Удалить()` каскаден,
поэтому перед ним под финальной транзакционной блокировкой повторно
проверяется отсутствие **любых** подчинённых счетов; иначе `409 conflict`
без удаления. В `Управляемом` режиме create/delete берут исключительную
`БлокировкуДанных` всей точной таблицы плана без полей (не точечный `ДЛЯ
ИЗМЕНЕНИЯ`): это сериализует вставку счёта/подчинённого со штатной записью
и закрывает гонку между проверкой и удалением. В
`Автоматическом`/смешанном режиме такая гарантия не доказывается, поэтому
create/delete получают явный `403 operation_not_allowed` уже на preview (и
повторно при резервации/финале), а update/mark используют
параметризованный `ДЛЯ ИЗМЕНЕНИЯ` существующей строки. Универсальной
gap-гарантии нет; платформенная блокировка и проверки кода/детей
выполняются в области данных, которую видит сеанс, и счёт другого
разделителя не является ребёнком этой точной ссылки.
Предопределённые счета целями не являются. Входящие ссылки и проводки
не проверяются: срез предназначен для удаления неиспользованного счёта;
сервис не создаёт и не меняет движения.

**Разделение данных.** Active partition не поддерживается. Перед
preview/reservation/финалом проверяется состав `Метаданные.ОбщиеРеквизиты`:
`РазделениеДанныхОбщегоРеквизита.Разделять`, только точный
`Состав.Найти(МетаЦели)` (сбой или не-точный элемент — отказ, не
«отсутствие»), `ИспользованиеОбщегоРеквизита`
(`Авто`/`Использовать`/`НеИспользовать`), `АвтоИспользованиеОбщегоРеквизита`,
а также `УсловноеРазделение` общего реквизита и элемента состава (константа
или `Булево`). Условия conjunctive: одно доказанное `Ложь` отключает
разделитель. Различаются отсутствие условия, условный `false`, активное и
неизвестное состояние. Допускается «нет участия» разделителя. В managed
допускается статическое отключение литеральной `Ложью` и отключение
boolean-константой, прочитанной как `Ложь` (право чтения, точное разрешение
`Константа.<Имя>`), где константа удерживается разделяемо и значение
перепроверяется под блокировкой. В automatic/mixed любое условное отключение
(литеральная `Ложь` или константа) отвергается; допускается только отсутствие
участия. Активное, безусловное, неизвестное или нечитаемое условие
отвергается в любом режиме. Решение не выводится из
параметров сеанса и не подменяет разделение. В `Управляемом` режиме сначала
фиксируется служебная строка; затем отдельной блокировкой — отсортированные
разделяемые константы; под ними выполняется strict-сравнение набора
зависимостей; затем отдельной
управляемой блокировкой фиксируется цель (вся таблица для create/delete или
точная строка для update/mark), после чего условие повторно проверяется под
обеими блокировками до CAS/кода/детей/мутации. Разделители и константы не
изменяются. В `Автоматическом`/смешанном режиме условное отключение
(литеральная `Ложь` или константа) отвергается fail-closed; активное
разделение не поддерживается, межобластная
гарантия не обещается. Terminal GET/повтор читает сохранённый план и
результат без проверки разделения. Это статическая граница, а не native
PASS.

План `account-v1` содержит `format,mode,valueEncoding,target,operation,
precondition,changes,postconditions`. Для update/mark/delete `precondition`
— `{reference,state}`; `state` — `Версия` (строка `ВерсияДанных` только
читается), `Код`, `Наименование`, `Вид`, `ПометкаУдаления`,
`Предопределенный`. Apply в финальной транзакции сравнивает версию и весь
снимок; расхождение — `409 conflict` без записи. `ВерсияДанных` не
записывается, постусловия проверяются по полям. Для create `precondition` —
`{Код}`; занятость повторно проверяется под блокировкой. Результат —
`{target,reference,state}` или `{target,reference,exists:false}`; `state`
результата не содержит версию. GET/точный повтор читают сохранённый план и
результат без живой схемы. Движения и проводки не создаются и не меняются;
`ОбменДанными.Загрузка` не выставляется.

**Схема (read-only GET).** `GET /v1/metadata/description/?metadataName=
ПланСчетов.<Имя>` для класса `ПланСчетов` публикует фактические `codeMask`,
`codeLength`, `descriptionLength`, `checkUnique`, `maxExtDimensionCount`,
`hierarchical`, `kindField` (имя, тип `ВидСчета` и канонические русские значения; XML-имена значений принимаются на входе),
`accountingFlags`, `extDimensionAccountingFlags` и `extDimensionTypes`.
`checkUnique` публикуется как свойство метаданных, но занятость кода
проверяется всегда. Это описание схемы, а не разрешение записи; значения счетов и движения не
читаются. `GET /v1/metadata/objects/?class=ПланСчетов` перечисляет планы
счетов текущей ИБ.

**Граница проверки.** На локальном кандидате в тестовой ИБ `8.3.27.2214`
подтверждены create/replay, rename, stale update `409` без изменения, mark
и direct delete. Независимое чтение проверяло код, имя, вид,
`Предопределенный`, родителя, пометку, отсутствие детей и проводок.
`status` и `audit` сверены для каждого apply. Не проверялись отказ
при наличии дочерних счетов, конкурентная запись, активное разделение и
отдельный неполноправный сеанс; неизменность всех проводок не доказана.

### 5.17. План видов расчёта: непредопределённый вид (`calculation-type-v1`, прямой HTTP)

Срез не вводит новых маршрутов: используются те же
`/v1/operations/preview/`, `/apply/` и `GET /{operationId}/`. Цель — точный
`ПланВидовРасчета.<Имя>` из метаданных подключённой ИБ; другие классы,
`AIR_*` и неточное имя отклоняются. Виды — `object.create`, `object.update`,
`object.mark_deleted`, `object.delete`, descriptor 1. В
`info.operations`/`admission.operations` они **не входят** и объявлены в `info.directHttp.calculationTypes`;
серверный допуск структурный. `descriptorVersion` в корне preview не
передаётся: descriptor 1 неявный, `mode`/`load` в `parameters` не
принимаются, `ordinary` неявный.

Неподдержанная цель, цель другого класса, числовой код, составной или
неприменимый реквизит получают структурный отказ; отката на другой срез или
режим нет. Срез — объектный цикл **вида расчёта**, а не расчёт: сервис не запускает
расчёт, не пишет движения и регистры, не меняет базовые/ведущие/вытесняющие
виды, табличные части, системные поля и `ОбменДанными.Загрузка`. Обработчики
и подписки, включая регистрацию обмена, не отключаются; их побочные действия
не обещаются.

**Создание (`object.create`).** `parameters` содержит только `target` и
`fields`; `fields` — ровно `Код` и `Наименование`:

```json
{
  "schemaVersion": 1,
  "operationKind": "object.create",
  "parameters": {
    "target": "ПланВидовРасчета.Удержания",
    "fields": {
      "Код": "A13",
      "Наименование": "AIDW-<метка>"
    }
  }
}
```

`Код` и его квалификаторы берутся из фактических метаданных цели:
`ТипКодаПланаВидовРасчета`, `ДлинаКода`, `ДопустимаяДлинаКода`.
Поддерживается только строковый код; числовой код плана явно отвергается
(`403 operation_not_allowed`), а не читается как строка. Свободный код
обязателен: занятый код — `409 conflict`. Проверка выполняется на preview и
повторно под финальной управляемой блокировкой всей точной таблицы плана.
Сервер не назначает код, не заполняет предопределённость, зависимости и
табличные части; предопределённые цели не поддерживаются. После одной
штатной `СоздатьВидРасчета()`/`Записать()` объект перечитывается: код, имя,
`ПометкаУдаления = false` и `Предопределенный = false` подтверждаются
полями.

**Обновление (`object.update`).** `parameters`:
`{target, reference:{type:"ПланВидовРасчетаСсылка.<Имя>",value:"<uuid>"},
fields:{...}}`. Допускаются `Наименование` и собственные простые реквизиты
из малой безопасной матрицы: `Строка`, `Число` (каноническая десятичная
строка, как в typed-v1) и `Булево`. Составной тип, ссылки, дата,
хранилище, ТЧ, системные поля и неизвестное имя отклоняются. Служебные
имена `Версия`, `reference`, `state`, `exists` собственными реквизитами не
принимаются. `Код` при update неизменяем; `Наименование` можно не передавать,
если меняются только собственные реквизиты. `reference` — точная
типизированная ссылка этого же плана; предопределённый или помеченный вид
отклоняется.

**Пометка (`object.mark_deleted`).** `parameters`: `{target, reference}`.
Уже помеченный или предопределённый вид — отказ. Пометка ставится одним
штатным `УстановитьПометкуУдаления(Истина)` (один аргумент; HBK 8.3.27.2214),
без каскада; код и имя сохраняются.

**Прямое удаление (`object.delete`).** `parameters`: `{target, reference}`;
пометка не требуется и не снимается. Удаляет один штатный `Объект.Удалить()`
по точной ссылке. Каскад и проверка входящих ссылок не выполняются и не
обещаются: ссылки на удалённый вид могут остаться, а зависимые данные не
переписываются. Для удаления неиспользованного вида это решение оператора.

**Режимы и блокировки.** `object.create` требует управляемого режима
блокировки данных: в `Управляемом` режиме берётся исключительная
`БлокировкаДанных` всей точной таблицы плана без полей, поэтому свободный
код проверяется до вставки. В `Автоматическом`/смешанном режиме create явно
отклоняется (`403 operation_not_allowed`) на preview, при резервации и в
финале. `object.update`/`mark_deleted`/`delete` используют параметризованный
запрос с точным отбором `ГДЕ Т.Ссылка = &Ссылка ... ДЛЯ ИЗМЕНЕНИЯ`.
В File-варианте `Автоматического`/смешанного режима `ДЛЯ ИЗМЕНЕНИЯ`
может блокировать целые таблицы цели (HBK 8.3.27.2214,
`FORUPDATEStatement`), а не только строку; row-level блокировка и
универсальная gap-гарантия не обещаются.
Строка `lock` в `info.directHttp.calculationTypes` — статический
descriptor, а не runtime-проба: `exact-row-for-update-mark-delete`
относится к managed или точному query selection, а не к File
automatic/mixed.

**Разделение данных.** Active partition не поддерживается. Перед
preview/reservation/финалом проверяется состав `Метаданные.ОбщиеРеквизиты`
тем же fail-closed правилом, что и для счёта (`Разделять`,
`Состав.Найти(МетаЦели)`, `Использование`/`АвтоИспользование`,
`УсловноеРазделение`); допускается только отсутствие участия. В managed
разрешены статическое отключение литеральной `Ложью` и boolean-константа
`Ложь` с удержанием и повторной проверкой. В `Управляемом` режиме
порядок: служебная строка операции; отдельная блокировка отсортированных
разделяемых констант; strict-сравнение набора; отдельная блокировка цели
(вся таблица для create, точная строка для остальных); повторная проверка
до CAS/мутации. В `Автоматическом`/смешанном режиме условное отключение
(литеральная `Ложь` или константа) отвергается; допускается только
отсутствие участия.
Terminal GET/повтор читает сохранённый план и результат без
живой схемы и без проверки разделения.

**План и CAS.** План `calculation-type-v1` содержит `format`, `mode`,
`valueEncoding`, `target`, `operation`, `codeType`, `attributeKinds`,
`precondition`, `changes`, `postconditions`. Для update/mark/delete
`precondition` — `{reference,state}`; `state` — прочитанная `Версия`
(`ВерсияДанных` только читается), `Код`, `Наименование`, `ПометкаУдаления`,
`Предопределенный` и снимки изменяемых собственных реквизитов. Apply в
финальной транзакции сравнивает версию и весь снимок; расхождение —
`409 conflict` без записи. Для create `precondition` — `{Код}`, занятость
повторно проверяется под блокировкой. `attributeKinds` фиксирует виды
затронутых собственных реквизитов, поэтому сохранённые формы читаются без
живой схемы. Результат — `{target,reference,state}` или
`{target,reference,exists:false}`; `state` результата не содержит версию.
При потере ответа автоматический повтор не выполняется: сначала status и
независимое чтение.

**Схема (read-only GET).** `GET /v1/metadata/description/?metadataName=
ПланВидовРасчета.<Имя>` для класса `ПланВидовРасчета` публикует фактические
`referenceType`, `codeType`, `codeLength`, `codeAllowedLength`,
`descriptionLength`, `updateFields` (Наименование и применимые собственные
скалярные реквизиты), `updateValueKinds`, `codeRule`, `updateRule` и
`predefined`. Это описание схемы, а не разрешение записи; виды расчёта не
читаются. `GET /v1/metadata/objects/?class=ПланВидовРасчета` перечисляет
планы видов расчёта текущей ИБ.

**Граница проверки.** Ограниченный цикл выполнен на локальном кандидате
в тестовой ИБ `8.3.27.2214`, с управляемыми блокировками и без активного
разделения цели. HTTP create/replay,
update `КраткоеНаименование`, stale `409` с `failed/mutation:none`,
noncanonical ref `400` без изменения состояния, mark и direct delete без
unmark; независимое
чтение полей, status/audit и отсутствие вида после delete подтверждены.
Контроли расчёта зарплаты — только счётчики, не полная сверка данных;
побочные эффекты обработчиков не аудировались. Таблицы базовых и вытесняющих
видов расчёта отдельно не прочитаны;
automatic/mixed, другие планы, конкурентная запись, active partition,
числовой код, составной/ссылочный реквизит и отдельный неполноправный
сеанс не проверялись. CFE сохраняет **статический**
`nativeStatus:"not-verified;documented-boundary"`; это не runtime-проба и
не утверждение о непроверенности конкретной активной сборки.

### 5.18. План обмена: узел без запуска обмена (`exchange-node-v1`, прямой HTTP)

Срез не вводит новых маршрутов: используются те же
`/v1/operations/preview/`, `/apply/` и `GET /{operationId}/`. Цель — точный
`ПланОбмена.<Имя>` из живых метаданных подключённой ИБ; имя плана не
перечисляется allowlist’ом. Цель проверяется как точное семейство
`ПланОбмена.` и типизированная V2-ссылка `ПланОбменаСсылка.<Имя>`; права,
managed-режим и разделение данных — условия допуска. Тест только со своим
новым узлом не задаёт дополнительных ограничений: коды штатных узлов или
признак текущего узла сами по себе не основания для отказа.

Виды — `object.create`, `object.update`, `object.mark_deleted`,
`object.delete`, descriptor 1. В `info.operations`/`admission.operations`
они **не входят** и объявлены в
`info.directHttp.exchangeNodes`; `exchangeNodes.operationKinds` содержит
ровно эти четыре вида. `descriptorVersion` в корне preview не передаётся:
descriptor 1 неявный, `mode`/`load` в `parameters` не принимаются,
`ordinary` неявный.

Срез — объектный цикл **узла плана обмена**, а не обмен: сервис не
запускает обмен, не проверяет подключение, не вызывает
`ВыбратьИзменения`, не создаёт и не удаляет регистрации изменений, не
запускает задания и не выполняет инициализацию. Обработчики и подписки не
отключаются и не обходятся; платформа и hooks могут отказать в записи или
иметь собственные эффекты, которые сервис не обещает и не отменяет.

**Создание (`object.create`).** `parameters` содержит только `target` и
`fields`; `fields` — ровно `Код` и `Наименование`:

```json
{
  "schemaVersion": 1,
  "operationKind": "object.create",
  "parameters": {
    "target": "ПланОбмена.<Имя>",
    "fields": {
      "Код": "T14",
      "Наименование": "AIDW-<метка>"
    }
  }
}
```

`Код` проверяется только по метаданным цели: это строка с `ДлинаКода` и
`ДопустимаяДлинаКода` (у плана обмена нет `ТипКода`); ASCII/Unicode/`000`/
`001` не являются отдельной политикой сервиса. Свободный код определяется
query-семантикой точной таблицы плана: занятый код — `409 conflict`,
проверка повторяется под финальной managed-блокировкой. После
`СоздатьУзел()` и присваивания `Код`/`Наименование`, до `Записать()`, у
нового объекта проверяются фактически присвоенный код, `ЭтотУзел=false` и
счётчики `0/0`; после одной штатной `Записать()` объект перечитывается и
сверяется с естественными инвариантами нового узла. Операция не назначает
системные поля обмена, табличные части
и не добавляет коды, которых нет в `fields`.

**Обновление (`object.update`).** `parameters`:
`{target, reference:{type:"ПланОбменаСсылка.<Имя>",value:"<uuid>"},
fields:{Наименование:"..."}}`; среди операций над существующим узлом
только update принимает `fields` (create принимает `fields` с `Код` и
`Наименование`). Принимается ровно одно поле — `Наименование`. Код,
`ЭтотУзел`, счётчики и
системные поля обмена не присваиваются: сервис сохраняет фактические
значения и сверяет полный снимок CAS. Текущий узел, его
`ЭтотУзел()`-ссылка и live-флаг не являются отдельным запретом: операция
идёт по exact reference, а решение о допустимости остаётся платформе и
hooks.

**Пометка (`object.mark_deleted`).** `parameters`: `{target, reference}`;
`fields` не принимаются. Пометка ставится одним штатным
`УстановитьПометкуУдаления(Истина)` (один аргумент; HBK 8.3.27.2214) без
сервисного каскада; код, `ЭтотУзел` и счётчики сохраняются. Текущий узел
не является специальным запретом сервиса.

**Прямое удаление (`object.delete`).** `parameters`: `{target, reference}`;
пометка не требуется и не снимается. Удаляет один штатный `Объект.Удалить()`
по точной ссылке; сервис не выполняет fallback, не меняет другие поля и не
вызывает обмен. Сервис не выполняет собственный каскад; платформа и hooks
могут отказать или иметь эффекты, включая связанные данные; сервис не
обещает отсутствие таких эффектов и
не очищает регистрации изменений.

**Режимы и блокировки.** Все четыре вида требуют управляемого режима:
глобальный режим и `РежимУправленияБлокировкойДанных` точного плана
должны быть `Управляемый`; иначе preview/apply отклоняются
(`403 operation_not_allowed`). `object.create` берёт исключительную
`БлокировкаДанных` всей точной таблицы плана без полей;
`update`/`mark_deleted`/`delete` — точную строку `Ссылка`. Row-level и
универсальная gap-гарантия не обещаются; в File managed блокировка может
затрагивать больше строк, чем точная цель. Строка `lock` в
`info.directHttp.exchangeNodes` — статический descriptor, не runtime-проба.

**Разделение данных.** Active partition не поддерживается. Перед
preview/reservation/финалом проверяется состав `Метаданные.ОбщиеРеквизиты`
тем же fail-closed правилом, что и для счёта; в `Управляемом` режиме
порядок: служебная строка операции; отсортированные разделяемые константы;
strict-сравнение; отдельная блокировка цели (вся таблица для create, точная
строка для остальных); повторная проверка до CAS/мутации. Terminal GET и
точный повтор читают сохранённый план и результат без живой схемы и без
проверки разделения.

**План, CAS и счётчики.** План `exchange-node-v1` содержит `format`, `mode`,
`valueEncoding`, `target`, `operation`, `codeType`, `codeLength`,
`codeAllowedLength`, `descriptionLength`, `precondition`, `changes`,
`postconditions`. Для create `precondition` — `{Код}`; для update/mark/
delete — `{reference,state}`. `state` — прочитанная `Версия`
(`ВерсияДанных` только читается), `Код`, `Наименование`,
`ПометкаУдаления`, `ЭтотУзел`, `НомерОтправленного`, `НомерПринятого`;
apply сверяет версию и весь снимок, включая фактические `ЭтотУзел` и
счётчики, без ожидания `current=false` или `reference<>current`.
`postconditions` имеют три формы: create — `{exists,current,countersUnchanged}`
(natural new-node), update/mark — `{referenceUnchanged,codeUnchanged,
flagCountersPreserved}`, delete — `{exists:false}`. Результат —
`{target,reference,state}` или `{target,reference,exists:false}`. Счётчики
читаются и сравниваются, но не присваиваются и не инкрементируются.

**Архив и terminal.** Сохранённый план/результат читаются metadata-free:
target проверяется как точное каноническое семейство `ПланОбмена.`, тег
ссылки привязан к target, ссылка и состояние — strict shape; nil UUID
отклоняется, `codeLength`/`descriptionLength` целые положительные,
счётчики целые неотрицательные. Terminal не зависит от живой схемы и не
требует текущего узла или `ЭтотУзел=false` в сохранённом существующем
состоянии.

**Схема (read-only GET).** `GET /v1/metadata/description/?metadataName=
ПланОбмена.<Имя>` для класса `ПланОбмена` публикует фактические
`referenceType`, `codeType`, `codeLength`, `codeAllowedLength`,
`descriptionLength`, `updateFields` (только `Наименование`),
`updateValueKinds`, `codeRule`, `updateRule`, `predefined` (не
поддерживается) и `counters`. Это описание схемы, а не разрешение записи;
узлы не читаются. `GET /v1/metadata/objects/?class=ПланОбмена`
перечисляет планы обмена текущей ИБ.

**Граница проверки.** На локальном кандидате в тестовой ИБ `8.3.27.2214`
подтверждены установка, create/replay, rename, stale conflict, структурные
отказы, mark и direct delete только собственного нового узла. Штатные узлы
не менялись. Таблица `ПланОбмена.<Имя>.Изменения` не была доступна для
независимой проверки; отсутствие всех регистраций или побочных эффектов не
доказано. Другие планы, изменение текущего узла, эффекты обработчиков и конкурентная
запись не проверялись. `nativeStatus` и `lock` — статические метки, не
проверка фактического сеанса.

### 5.19. `workflow-object-v1`: бизнес-процессы и задачи без запуска

**Область.** Один общий lifecycle для точных
`БизнесПроцесс.<Имя>` и `Задача.<Имя>`: `object.create`,
`object.update`, `object.mark_deleted`, `object.delete`, `ordinary`,
descriptor 1. `objectKind`, `mode` и явный `descriptorVersion` в
`parameters` не принимаются. Имена целей нативного сценария и его условия
не являются allowlist или фильтром допуска:
цель, реквизиты, адресация и права берутся из метаданных подключённой ИБ.
Срез объявлен в `info.directHttp.workflowObjects`; `info.operations` и
`admission.operations` его не перечисляют.

**Формы запроса.** `create` — `{target,fields}`; `update` —
`{target,reference:{type:"БизнесПроцессСсылка.<Имя>"|"ЗадачаСсылка.<Имя>",
value:"<uuid>"},fields}`; `mark_deleted`/`delete` — `{target,reference}`.
`fields` — непустой объект; неизвестное, стандартное защищённое или
неподдержанное поле отклоняет весь запрос (`400`/`403`), частичного
пропуска нет.

**Поля.** Разрешены `Наименование` (стандартное или собственное — что
фактически есть в метаданных), `Дата` только на create и собственные
реквизиты простого типа: строка, число, булево, дата, точная существующая
ссылка. Составной ссылочный реквизит принимается только если **все**
фактические варианты типа являются поддерживаемыми точными ссылками;
перечисление, смешанный/непредставимый составной тип, хранилище, двоичные
данные, `УникальныйИдентификатор` и табличные части отклоняются целиком.
Ссылка передаётся парой `{type,value}`: `type` — точный тег варианта,
`value` — канонический непустой UUID существующего объекта; проверяются
тип, право чтения и существование (на apply — повторно, отсутствие даёт
`409 conflict`). Стандартная `ТочкаМаршрута` задачи — специальная
route-point ссылка (HBK 8.3.27.2214 object715): в `state`/результате она
кодируется `{type:"ТочкаМаршрутаБизнесПроцессаСсылка.<ИмяБП>",
value:"<имя точки>"}`, а не UUID; в `fields` route point не принимается.
Число принимается JSON-числом или канонической десятичной строкой и
сохраняется как каноническая строка. Дата — каноническая строка
по квалификаторам метаданных (`YYYY-MM-DD` или `YYYY-MM-DDTHH:MM:SS`).

**Адресация задачи.** `РеквизитыАдресации` (HBK 8.3.27.2214, object 1513)
принимаются как отдельная коллекция полей (`Исполнитель`,
`РольИсполнителя`, `ОсновнойОбъектАдресации`,
`ДополнительныйОбъектАдресации` — по фактическим метаданным цели), на
create и update. Значения адресации — точные существующие ссылки; для
`ОсновнойОбъектАдресации`/`ДополнительныйОбъектАдресации` тип
`Characteristic.ОбъектыАдресацииЗадач` раскрывается в фактические
варианты. Присваивание адресации — обычная запись: штатный `ПередЗаписью`
задачи может создать/обновить группу исполнителей задач; сервис этот
hook не вызывает вручную, не обходит и не обещает отсутствия его эффектов.

**Create.** Штатный `СоздатьБизнесПроцесс()` или `СоздатьЗадачу()`; номер
назначает платформа (`Автонумерация`), сервис его не присваивает. `Дата`
и доступное `Наименование` передаются подготовленными; `Наименование`
непустое. До записи стандартные флаги/связи не присваиваются; после одной
`Записать()` объект перечитывается, проверяются запрошенные поля и
фактическое начальное состояние: `Стартован=false`, `Завершен=false`,
`ВедущаяЗадача=null` для бизнес-процесса; `Выполнена=false`,
`БизнесПроцесс=null`, `ТочкаМаршрута=null` для задачи; `ПометкаУдаления=false`;
при `Автонумерация=true` номер непустой. `postconditions` create —
`{exists,standardState,numberAuto}`. `Номер` в `state`/результате —
типизированная пара `{kind:"string"|"number",value:"..."}`: строковый номер
сохраняется как фактическая строка (включая пробелы), числовой — в
канонической десятичной записи; тип различается. При `Автонумерация=true`
пустой/пробельный строковый номер и числовой `0` считаются незаполненными;
сервис номер не присваивает.

**Update.** Принимаются `Наименование`, собственные скалярные/ссылочные
реквизиты и адресация. `Дата`, `Номер`, `ПометкаУдаления`, стандартные
флаги/связи и `ВерсияДанных` не присваиваются. Сохранённый precondition
содержит точную ссылку, `Версию` (`ВерсияДанных` только читается),
фактические `Номер` (`{kind,value}`), `Дата`, `ПометкаУдаления`,
стандартные флаги/связи и значения запрошенных полей. Apply сверяет
версию и весь снимок, затем
пишет только `fields`; после записи проверяются точные значения полей и
сохранность стандартного состояния. `postconditions` update —
`{referenceUnchanged,standardStatePreserved,fieldsExact}`.

**Mark.** Один штатный `УстановитьПометкуУдаления(Истина)` (один аргумент;
HBK 8.3.27.2214), без второго аргумента, без снятия пометки и без
сервисного каскада. Стандартные флаги/связи, номер и дата сохраняются и
сверяются. Пометка задачи, связанной с бизнес-процессом, может запустить
логику процесса в hook; сервис её не обходит и не обещает отсутствия
эффектов. `postconditions` mark —
`{referenceUnchanged,standardStatePreserved,mark}`.

**Delete.** Один штатный `Объект.Удалить()` по точной ссылке; пометка не
требуется и не снимается. Сервис не выполняет каскад, не проверяет
входящие ссылки/связанные задачи/предопределённость и не обещает
ссылочной целостности; платформа и hooks могут отказать или иметь
эффекты. `postconditions` delete — `{exists:false}`.

**План, CAS, архив и terminal.** Формат `workflow-object-v1` — один
дискриминированный формат обоих семейств: `format`, `mode`,
`valueEncoding`, `target`, `family`, `operation`, `attributeKinds`,
`precondition`, `changes`, `postconditions`. `family` —
`business-process`/`task`, выводится из точного target; `attributeKinds` —
карта имя→`string|number|boolean|date|reference`. Сохранённые план и
результат читаются metadata-free: точный target/семейство/тег ссылки,
strict shape, канонические UUID (nil отклоняется), значения по сохранённым
видам, `postconditions` строго по операции, хеш результата. Terminal GET и
точный повтор не требуют живой схемы; `status`/`audit` — обычные.

**Допуск, режимы и разделение.** Требуются административный допуск,
права `Добавление/Изменение/Удаление` и `Чтение` цели, управляемый режим
блокировки (глобальный и `РежимУправленияБлокировкойДанных` цели —
`Управляемый`), отсутствие активного разделения по общему правилу.
`create` блокирует всю точную таблицу семейства, `update`/`mark`/`delete` —
точную строку. Строка `lock` в `info.directHttp.workflowObjects` —
статический descriptor, не runtime-проба.

**Обычные hooks и границы.** Сервис не вызывает `Старт()`,
`Выполнить()`, маршрутизацию, `Заполнить()`, `ПроверитьЗаполнение()`,
не включает режим загрузки обмена и не обходит hooks. Hooks могут иметь
собственные эффекты, включая группу исполнителей задачи и связанную
логику процесса; state-postconditions проверяют обещанное состояние цели,
но не обещают отката нетранзакционных эффектов hook. Метаданные не
подменяют проверки заполнения и обработчики платформы.

**Схема (read-only GET).** `GET /v1/metadata/description/?metadataName=
БизнесПроцесс.<Имя>|Задача.<Имя>` публикует `referenceType`, `family`,
`standardAttributes`, `attributes`, `addressingAttributes`,
`tabularSections` и блок `workflow` с `createFields`, `updateFields`,
`addressingFields`, `attributeKinds`, `referenceTags`,
`unsupportedFields`, `fieldRule`, `compositeRule`, `numberRule`,
`dateRule`, `markRule`, `deleteRule`, `hooks`. Точная строка hooks в
descriptor: `ordinary-object-hooks-active;task-addressing-may-create-or-update-executor-group;marking-linked-task-may-run-process-logic;no-rollback-promise-for-non-transactional-effects`. Это описание схемы, а не
разрешение записи; значения, группы и объекты не читаются. Список
`GET /v1/metadata/objects/?class=БизнесПроцесс|Задача` перечисляет
фактические объекты текущей ИБ.

**Граница проверки.** На локальном кандидате в тестовой ИБ `8.3.27.2214`
проверены две независимые цели — бизнес-процесс и задача: установка, create preview без
записи, create + replay, update, stale `409` failed/mutation `none`,
system-flag `400`, mark и direct delete без unmark, status/audit и
exact-UUID чтение. У процесса child tasks до mark/delete — `0`; задача
не выполнена, не принята и не связана с процессом. Штатный
`ПередЗаписью` задачи создал ровно одну опорную группу с пустой default
tuple; группа сохранена после удаления задачи, вручную не создавалась и
не удалялась. Два наблюдаемых регистра обмена не изменились; физические
`.Изменения` трёх объектов после прогона не читались. Это не гарантия для
всех таблиц и внешних эффектов. `nativeStatus` остаётся статическим
`not-verified;source-before-native`, не runtime-пробой. Полная матрица отказов,
повторная пометка `409`, update `Наименование`/адресации, automatic/mixed и
конкурентная запись не проверялись.

### 5.20. Сводная матрица прямого HTTP

Таблица — сводка по реализации; точные формы, примеры и ограничения семьи —
в §5.4–5.19. `descriptorVersion` не передаётся клиентом, кроме явного opt-in
`2` для шести каталожных видов; отсутствие поля означает `1`, явная `1`
отклоняется. Сохранённые версия/план/result определяют apply, status и точный
повтор, а не текущая схема цели. Терминальный GET metadata-free. Точный
терминальный повтор metadata-free для `object.create`, `constant.set`,
регистров, документов, ПВХ, счёта, вида расчёта, узла обмена, workflow и
каталожных v2; legacy catalog v1 на точном повторе сохраняет текущий
live-preflight допуска, цели и прав. Историческая квитанция `object.create`
читается по сохранённым target/tag/hash.

| `operationKind` | `descriptorVersion` | Семейство / формат плана | Результат | Режим блокировки |
|---|---:|---|---|---|
| `constant.set` | 1 | constant; строковый или `typed-v1` план | `{target,previousValue,value}` или `{target,valueEncoding,previousValue,value}` | только managed |
| `catalog.element.create` | 1 | catalog v1 (`precondition/changes/postconditions`) | `{target,reference,state}` | только managed |
| `catalog.element.update` / `mark_deleted` / `delete` | 1 | catalog v1 | `{target,reference,state}` / `{...,exists:false}` | только managed |
| `catalog.group.update` / `mark_deleted` / `delete` | 1 | catalog v1 (группа) | `{target,reference,state}` / `{...,exists:false}` | только managed |
| `catalog.row.add` / `update` / `delete` | 1 | catalog row (`mode`,`valueEncoding`,`precondition`,`changes`,`postconditions`) | `{target,reference,tabularSection,row...}` | только managed |
| `catalog.element.*` / `catalog.group.*` (update/mark/delete) | 2 | catalog v2 | `{target,reference,state}` / `{...,exists:false}` | только managed; владелец — представимый ref |
| `object.create` без `mode` | 1 | legacy catalog/ПВХ create | `{target,reference,objectKind}` | только managed |
| `object.create` с `mode` | 1 | `object-create-metadata-v1`; `ordinary`/`load` | `{target,reference,objectKind}` | только managed |
| `information_register.record.create/update/delete` | 1 | `information-register-record-v1` | `{target,key,record}` / `{target,key,exists:false}` | managed или auto существующей строки |
| `information_register.set.append/replace` | 1 | `information-register-set-v1` | `{target,filter,count,records}` | managed или auto bounded selection |
| `accumulation_register.set.append/replace` | 1 | `accumulation-register-set-v1` | `{target,registerKind,registrar,count,records}` | managed или auto bounded selection |
| `accounting_register.set.append/replace` | 1 | `accounting-register-set-v1` | `{target,chartOfAccounts,correspondence,registrar,count,records}` | managed или auto bounded selection |
| `document.create/update/mark_deleted/delete` | 1 | `document-v1` | `{target,reference,operation,requested,actual,computed}` | managed; auto — service row + exact row для update/mark/delete |
| `document.post` | 1 | `document-post-v1` | `{target,reference,posted:true}` | managed/auto — точная ссылка документа |
| `catalog.element.edit` | 1 | `catalog-element-edit-v1` | `{target,reference,operation,requested,actual,computed}` | только managed |
| ПВХ `object.create`; `object.update`/`mark_deleted`/`delete` | 1 | create — legacy; остальные — `characteristic-type-v1` | create — `{target,reference,objectKind}`; остальные — `{target,reference,state}` / `{...,exists:false}` | create — только managed; остальные managed/auto |
| Счёт `object.create`; `object.update`/`mark_deleted`/`delete` | 1 | `account-v1` | `{target,reference,state}` / `{...,exists:false}` | create/delete только managed; update/mark managed/auto |
| Вид расчёта `object.create`; `object.update`/`mark_deleted`/`delete` | 1 | `calculation-type-v1` | `{target,reference,state}` / `{...,exists:false}` | create только managed; остальные managed/auto |
| План обмена `object.create/update/mark_deleted/delete` | 1 | `exchange-node-v1` | `{target,reference,state}` / `{...,exists:false}` | только managed |
| Бизнес-процесс/задача `object.create/update/mark_deleted/delete` | 1 | `workflow-object-v1` | `{target,reference,state}` / `{...,exists:false}` | только managed |

`object.create` выбирает семейство по точному `target`: legacy справочник/
ПВХ, metadata-режим, счёт, вид расчёта, узел обмена или workflow. Только эти
семейства и только перечисленные виды входят в прямой HTTP; `info.operations`
и `admission.operations` остаются совместимым сокращённым представлением, а
расширенные виды объявляются в `info.directHttp` (§4).

Новая мутация сверяет режим блокировки до записи preview и повторно в
резервации до привязки ключа. Для managed-only строк автоматический/
смешанный режим даёт fail-closed `403 operation_not_allowed` без preview и
без binding; уже сохранённый pending не принимается. Неизвестный глобальный
режим блокировки не подменяется автоматической веткой: новая мутация
отклоняется, а служебные блокировки завершаются fail closed. Status и
терминальное чтение не зависят от текущей бизнес-цели и режима её финала.
Разделение данных: допускается только отсутствие участия; в managed
разрешено статическое отключение литеральной `Ложью` и константой `Ложь` с
удержанием и повторной проверкой; в automatic/mixed любое условное
отключение (литеральная `Ложь` или константа) отклоняется; неизвестное,
нечитаемое или активное условие — отказ.

Лимиты: тело запроса 262 144 байта; ответ 1 048 576 байт; строка 65 536
символов; `maxParameters=64` не является универсальным и не применяется к
metadata-create; до 100 записей одной наборной операции; preview TTL 300 с;
аренда применения 600 с; хранение операции не менее 86 400 с. Это wire/data-
предохранители, а не ресурсные квоты публикации; `maxOperations=100` — предел
списка, не batch-режим.

## 6. Конверты и ошибки


| Где | Успех | Ошибка |
|---|---|---|
| `ping`, `info` | Диагностический JSON без `schemaVersion` | `{success:false, service, code, message, details:{errorClass}}`; без `correlationId` |
| metadata | `{success:true, items:[...]}` или `{success:true, object:{...}}`; без `schemaVersion` и `correlationId` | Конверт отказа: `success:false, schemaVersion:1, code, message, details, correlationId` |
| preview / apply до принятия / status — отказ | — | Конверт отказа; `operationId` — только у apply, если операция уже известна |
| apply после принятия / status | Конверт операции `{success, schemaVersion, operationId, operationKind, descriptorVersion, status, final, mutation, createdAt, updatedAt, previewExpiresAt, correlationId, result, error, audit}`; у apply есть `deduplicated` | `failed`/`unknown` — тоже конверт операции; HTTP 500 без тела после принятия apply — недостоверный ответ, нужен GET |

Для записи регистра сведений `409 conflict` различается по месту проверки.
До принятия apply (резервация, в том числе проверка
периодичности/совместимости сохранённого плана) — это обычный
error-конверт §6.3: операция остаётся `previewed`, idempotency-ключ не
привязан, нужен новый preview. После принятия apply (финальная транзакция:
CAS, живая схема или plan drift) — сохранённый terminal `failed` в
operation-конверте; точный повтор возвращает `deduplicated` `failed`, а не
новый preflight.

`X-Correlation-Id` — 1..128 символов `[A-Za-z0-9._:-]`; без него генерируется
UUID. Metadata-успех correlation не возвращает, ошибка возвращает. Основные
коды: `400 invalid_request`/`invalid_parameter`, `401 unauthenticated`,
`403 user_not_admitted`/`operation_not_allowed`, `404 target_not_found`/
`unknown_operation`, `409 conflict`/`preview_expired`/`preview_mismatch`/
`idempotency_conflict`, `413 request_too_large`/`response_limit_exceeded`,
`500 apply_failed`/`outcome_unknown`/`internal_error`.

## 7. Preview → apply → status

1. **Preview.** `POST /v1/operations/preview/` с `schemaVersion:1`,
   `operationKind`, `parameters`. Для `constant.set` — `target`, `value` и
   необязательный `expectedValue`; `value` — простая строка для строковой
   константы либо типизированный объект §5.4. Для element-операций —
   `fields`/`reference`; для `object.create` — `objectKind`, `fields` и
   необязательный `mode`; для
   групповых видов — `reference` и (только update) `fields` §5.6; для
   `catalog.row.*` — `reference`, `tabularSection`, `fields` и/или `selector`
   §5.7; для `information_register.record.*` — обязательный
   `mode:"ordinary"`, `target`, полный `key` и (кроме delete) `fields`
   §5.10. Ответ
   `200` содержит `operationId`, `previewToken`, `expiresAt`, `correlationId`
   и неизменяемый `plan`. Данные не меняются; `previewToken` действует 300
   секунд. Для типизированного `constant.set` план содержит
   `valueEncoding:"typed-v1"`; для строкового он остаётся прежним.
2. **Apply.** `POST /v1/operations/apply/` с `schemaVersion:1`, `operationId`,
   `previewToken`, `idempotencyKey`. `operationKind`/`parameters`/`target` не
   передаются: используется сохранённый план и его `descriptorVersion`.
   Для `constant.set` и `object.create` до резервации проверяется служебный
   доступ (он не зависит от живой схемы и обязателен также для терминального
   точного повтора); allowlist, живая цель, схема и права новой мутации
   проверяются в транзакции резервации после token/key/TTL и до
   привязки ключа; серверное время
   перечитывается непосредственно перед привязкой, поэтому истёкший за время
   prebinding preview становится `expired` без binding. Для типизированной
   константы ссылки и `expectedValue`
   проверяются на preview и в финале (§5.4); для v2 в финальной транзакции
   повторяются допуск, права и CAS (§5.8). Для legacy catalog v1
   (элемент, группа, строки) проверка допуска и прав цели на входе apply
   происходит до резервации; остальные native-only виды проверяют допуск,
   живую цель и права новой мутации в резервации (см. ниже). Для
   `catalog.row.*` до резервации проверяются только допуск и права цели;
   `ВерсияДанных`, digest и selector читаются в финальной транзакции, поэтому
   CAS-конфликт сохраняется как `failed`/`409`, а не как отказ резервации.
   Для `information_register.record.*` до резервации проверяются владелец
   операции и служебные права; терминальный повтор и GET не читают живую
   схему и права цели. Новая мутация проверяет допуск, пригодность цели,
   периодичность сохранённого плана и права в резервации до привязки ключа,
   затем права повторно в финале. Несовместимость периодичности/плана в
   резервации — preflight `409 conflict` в error-конверте: операция остаётся
   `previewed`, idempotency-ключ не привязан, нужен новый preview. Ключ,
   текущий полный снимок и CAS читаются в финальной транзакции под
   блокировкой ключа (явной managed в `Управляемом` режиме либо
   `ДЛЯ ИЗМЕНЕНИЯ` в автоматическом/смешанном); их расхождение после
   принятия — сохранённый terminal `failed`/`409`. Именованный `403` в финале
   сохраняется как терминальный код.
   Для `information_register.set.append`/`replace` (§5.11) до резервации
   проверяются владелец, служебные права, живой основной отбор и
   неизменяемый план; терминальный повтор и GET читают сохранённый
   результат без живой схемы. В финале native-набор с проверенным отбором
   создаётся до первого чтения области; в `Автоматическом` режиме это
   CAS-чтение само идёт с `ДЛЯ ИЗМЕНЕНИЯ`, затем область сверяется с
   `precondition` и выполняется один `Набор.Записать(Ложь/Истина)`;
   расхождение до записи — terminal
   `failed/409`, после неё — `failed/500 apply_failed` только при
   подтверждённом rollback; иначе сохраняется `unknown`/`outcome_unknown`.
   Точный повтор терминального исхода не перечитывает живую схему цели для
   `object.create`, `constant.set`, регистров, документов, ПВХ, счёта, вида
   расчёта, узла обмена, workflow и каталожных v2 (§5.4, §5.8–5.19);
   legacy catalog v1 сохраняет live-preflight допуска, цели и прав.
   Apply не повторяется автоматически; точный
   повтор с теми же ID/токеном/ключом не создаёт второй мутации и для
   терминального исхода возвращает `deduplicated:true`. Повтор в `in_progress`
   — `409` с `Retry-After`; другой ключ — `409 idempotency_conflict`.
   `failed` — подтверждённый rollback, `unknown` — исход не подтверждён, это не
   откат и не успех.
3. **Status.** `GET /v1/operations/{operationId}/` без тела; `200` для известной
   операции, сохранённый `result`/`audit` (строковый или типизированный §5.4),
   без чтения текущего состояния цели;
   `404 unknown_operation` для чужой/неизвестной/очищенной. Если по первому
   снимку нельзя подтвердить владельца, ответ такой же. Исключение при
   повторном чтении под блокировкой после проверки владельца даёт
   `500 internal_error` с `correlationId`, без ID операции и текста исключения.
   Повторите GET с исходным ID после восстановления чтения. После успешного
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

Если при резервации или в финале apply сбой чтения служебной записи
не позволяет подтвердить исход, сервис возвращает HTTP 500 без тела.
То же происходит при сбое сохранения квитанции `applied`.
Сохранённое состояние выясняйте через GET. До истечения аренды у принятой
операции без финала возможен `in_progress`.

Если ответ apply потерян или недостоверен (timeout, обрыв, HTML/502,
невалидный JSON), не объявляйте rollback/успех и не повторяйте apply: сначала
GET по известному `operationId` до терминального статуса. Новый preview не
создавайте, пока не подтверждены `failed`/`expired`; для `applied` он не нужен,
для `unknown` — только после независимой проверки оператором. Автоматической
очистки записей в срезе нет; не удаляйте их для восстановления. У прямого HTTP нет отдельного клиентского переключателя apply; серверный допуск обязателен. Операции и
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
  На другой проверенной сборке подтверждено добавление двух строк `бит_СтатьиОборотов` в
  новый договор с независимой сверкой; изменение, удаление и повтор добавления
  в этом прогоне не выполнены. Срез
  поддерживает только реквизиты ТЧ, представимые typed-v1, и не является
  пакетной заменой ТЧ, API чтения или документным срезом §5.12.
  Обработчики и подписки активны: если они меняют ожидаемые строки, операция
  отклоняется. Конкурентный писатель, не соблюдающий блокировку, не исключён;
  остаточный риск принимает оператор. Номер строки — позиция на момент
  preview, а не постоянный идентификатор.
- **План видов характеристик: native evidence.** Срез
  `object.update`/`mark_deleted`/`delete` (§5.15) и `object.create` для ПВХ
  нативно подтверждены на dev-кандидате: create/replay, rename, stale conflict,
  mark, direct delete, полное независимое чтение описания типа,
  `Предопределенный=false`, preview без записи, status/аудит и структурные
  отказы. `ТипЗначения` проверяется на exact membership в `Мета.Тип`, но
  создаётся legacy defaults без наследования квалификаторов; ограничения
  метаданных публикуются отдельно в `valueType`, update запрещает смену типа,
  CAS сравнивает полное описание типа, пометка и удаление используют штатные
  методы. Не проверены другие ПВХ, квалификаторы примитивных типов в native,
  отдельный неполноправный сеанс, конкурентный писатель, RLS и другие
  конфигурации/СУБД. Непредставимая форма описания
  типа даёт явный отказ; это не доказательство поведения записи.
- **Документы: граница evidence.** Срез
  `document.create`/`update`/`mark_deleted`/`delete` (§5.12) нативно
  проверен на одной dev File-ИБ `8.3.27.2214`: прямым HTTP выполнены create
  и точный replay, update количества и шапки, append, update только шапки,
  replace и stale conflict; итоговая запись оставлена непроведённой и
  непомеченной, независимое чтение совпало по ссылке, дате/номеру, флагам и
  составу строк. Отдельный прогон подтвердил `mark_deleted`/`delete` новой
  непроведённой депозитной заявки. Изменение **проведённого** документа
  нативно не проверялось: контракт допускает его как ordinary-запись с
  сохранением флага, но не как проведение/отмену или гарантию учётной
  согласованности. Empty replace (`rows:[]`), несколько ТЧ
  одной операцией, другие документы/БД и конкурентность не проверялись.
  Поддержаны только шапка и колонки ТЧ, представимые
  typed-v1; иная фактическая форма — отказ, а не частичная проверка.
  Preview показывает полные ожидаемые строки запрошенных ТЧ; желаемые
  значения переданных колонок проверяются, а непереданных/вычисляемых —
  нет. `mark_deleted`
  проведённого документа отклоняется, так как платформенный метод пометки
  отменяет проведение; `delete` проведённого документа отклоняется, потому
  что физическое удаление может убрать движения. Ссылочная целостность не
  гарантируется. Обработчики и
  подписки активны; если они меняют ожидаемые значения, строки, флаги или
  неизменяемую ТЧ, операция отклоняется. После первой штатной записи
  расхождение не выдаётся за успех: `apply_failed`/500 возможен только при
  подтверждённом rollback, иначе lifecycle оставляет
  `unknown`/`outcome_unknown`. Блокировки не исключают писателя, не
  соблюдающего ту же блокировку, и не дают универсальной gap-гарантии.
- **Записи регистров сведений: граница evidence.** Проверенный срез —
  создание, изменение и удаление по полному ключу дневного
  регистра (§5.10).
  Поддержаны независимые непериодические и периодические
  (`Секунда`/`День`/`Месяц`/`Квартал`/`Год`) регистры;
  подчинённые регистратору, `Позиция регистратора`, непериодические без
  измерений, наборная запись с ограничивающим отбором, добавление/замещение
  набора и load-режим в срез §5.10 не входят (набор — отдельный §5.11).
  Режим блокировки не является
  отказом: в `Управляемом` режиме ставится явная исключительная блокировка
  полного ключа, включая отсутствующий `create`; в
  `Автоматическом`/смешанном — параметризованный `ДЛЯ ИЗМЕНЕНИЯ`, который
  в файловом варианте блокирует таблицы, в клиент-серверном — выбранные
  строки; универсальной гарантии gap lock для отсутствующего
  ключа/промежутка нет. Создание защищает `Записать(Ложь)`, поведение
  зависит от СУБД и RLS.
  Ни managed-, ни автоматическая блокировка не исключают писателя, не
  соблюдающего ту же блокировку. Preview и apply работают в области данных
  фактического исполнительного контекста (§2.2); одинаковые key и снимок в разных сеансах не доказывают
  неизменность или эквивалентность области. Разделение данных применяет
  платформа по своим правилам; сервис не читает условие разделения, не
  вводит отдельный guard и не доказывает race-safe область. Первая привязка
  ключа в автоматическом режиме опирается на
  штатную `CheckUnique` справочника; атомарность физического уникального
  индекса при одновременной первой привязке не доказана, исключение
  платформы откатывает резервацию и не повторяется автоматически.
  Строгий `ВЫБРАТЬ ПЕРВЫЕ 2` без `РАЗРЕШЕННЫЕ`, полный снимок и
  перечитывание уменьшают риск, но не доказывают изоляцию. Поддержаны только
  представимые typed-v1 измерения/ресурсы/реквизиты; иная фактическая форма
  — отказ. Обработчики и подписки активны; если они меняют ожидаемую запись,
  операция отклоняется.
- **Набор регистра сведений: граница evidence.** Нативно проверено
  добавление и замещение в ограниченных отборах одного дневного регистра
  на File-ИБ (§5.11). Срез поддерживает только независимый регистр с
  непустым основным отбором, до 100 строк области и типы, представимые
  typed-v1; подчинённые регистратору, `Позиция регистратора` и цели без
  основного отбора не адресуются. В файловом варианте автоматическая
  блокировка блокирует таблицы и транзакция Serializable по руководству
  платформы; в клиент-серверном автоматическом режиме уровень изоляции
  зависит от СУБД. Само финальное CAS-чтение ограничено
  `ВЫБРАТЬ ПЕРВЫЕ 101` по всей проекции и выполняется
  `ДЛЯ ИЗМЕНЕНИЯ`; в этом пределе покрываются все существующие видимые
  строки области, но пустой диапазон и конкурентная вставка не получают
  универсальной gap-гарантии. Для Repeatable Read фантомная вставка между
  CAS и `Записать(Истина)` может быть не видна повторному чтению, но
  попасть под замещение. Postcondition доказывает только видимую карту, не
  отсутствие такого фантома; универсальная сериализация и переносимость
  между областями сеанса не обещаются. Обработчики и подписки активны;
  если они меняют ожидаемую область, операция отклоняется. После первой
  штатной записи расхождение/ошибка не выдаётся за успех: HTTP 500
  `apply_failed` и terminal `failed` возможны только при подтверждённом
  rollback, иначе lifecycle оставляет `unknown`/`outcome_unknown`, а не
  объявляет откат. Публичные helper-ы БСП для разницы набора не
  используются: они не дают ограниченного состава, CAS и точного
  результата.
- **Движения регистра накопления: граница evidence.** Срез
  `accumulation_register.set.append`/`replace` (§5.13) в текущем изменении
  проверен статически и одним нативным циклом оборотного регистра на
  dev File-ИБ `8.3.27.2214` (локальный кандидат, §5.13). Поддержаны точный
  регистр накопления, точная ссылка документа-регистратора, обязательный
  полный `expectedRecords` с фактическими `НомерСтроки`, полный набор
  измерений/ресурсов/реквизитов и явный `ВидДвижения` для остатков;
  `НомерСтроки` не принимается и не является стабильной identity при
  замещении. В `Автоматическом` клиент-серверном режиме финальное
  CAS-чтение ограничено и не доказывает gap/area lock; фантомная вставка
  между CAS и `Записать(Истина)` остаётся риском оператора. Остатки, RLS
  в ограниченном сеансе, другие регистры, другие СУБД и конкурентность
  нативно не подтверждены. Обработчики и подписки активны; если они меняют ожидаемую
  область или флаги регистратора, операция отклоняется. Документ не
  пишется, не помечается и не проводится; это не отменяет побочных
  эффектов обычной записи набора.
- **Схема не право.** Metadata GET не разрешает запись; подсказки схемы о
  полях не учитывают права и состояние конкретной цели. Лимит ответа 1 MiB —
  предел формата, не квота платформы.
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
- Практические сценарии: [1С](1C-DEVELOPER-GUIDE.md#другие-формы-preview), [PHP](PHP-CLIENT-GUIDE.md#4-другие-операции-с-тем-же-клиентом) и [Python](PYTHON-CLIENT-GUIDE.md#4-другие-операции-с-тем-же-клиентом).
- [Описание поставки](../README.md).
