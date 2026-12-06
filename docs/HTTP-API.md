# Прямой HTTP API `AIDataWrite`

Справочник по маршрутам, допуску, типам и жизненному циклу HTTP-операций.

- Собранное расширение: [GitHub Release v0.3.0](https://github.com/vlikhobabin/write-mcp-public/releases/tag/v0.3.0).
- Установка и права: [руководство 1С](1C-DEVELOPER-GUIDE.md).
- Исходники маршрутов: [`src/HTTPServices/AIR_DataWrite.xml`](../extensions/http-write/src/HTTPServices/AIR_DataWrite.xml),
  [`Ext/Module.bsl`](../extensions/http-write/src/HTTPServices/AIR_DataWrite/Ext/Module.bsl).
- Схема метаданных: [`AIR_WriteMetadata`](../extensions/http-write/src/CommonModules/AIR_WriteMetadata/Ext/Module.bsl);
  допуск: [`AIR_WriteAdmission`](../extensions/http-write/src/CommonModules/AIR_WriteAdmission/Ext/Module.bsl).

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
  [`AIR_HTTPWrite`](../extensions/http-write/src/Roles/AIR_HTTPWrite/Ext/Rights.xml), но подойдёт любая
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
  "version": "0.3.0",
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
Записи независимого регистра сведений (непериодического или периодического)
объявляются только в
`directHttp.informationRegisterRecords` (§5.10): три HTTP-only вида, полный
типизированный ключ, отдельные `fields` и структурная цель по метаданным.
Эти виды также не входят в `info.operations`/`admission.operations` ради
совместимости с Go.
Ограниченный набор записей того же класса объявляется отдельно в
`directHttp.informationRegisterSets` (§5.11): `append`/`replace` по явному
непустому основному отбору, полные ключи и полная карта области. Эти виды
также не входят в `info.operations`/`admission.operations`.
Документы без проведения объявляются только в `directHttp.documents`
(§5.12): `create`/`update`/`mark_deleted`/`delete` по точному
`Документ.<Имя>` и ссылке, `document-v1`, шапка и несколько ТЧ. Эти виды
также не входят в `info.operations`/`admission.operations`, а `mark_deleted`
проведённого документа отклоняется, потому что платформенный метод пометки
отменяет проведение.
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
  }
}
```

## 5. Схема метаданных

### 5.1. Список и описание

`GET /v1/metadata/objects/?class=<Класс>`: `class` обязателен и
регистронезависим — `Константа`, `Справочник`, `Документ`, `РегистрСведений`. Ответ `200`:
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
всегда, даже если пусты. Для регистра сведений: `object` содержит `name`,
`metadataName`, `synonym`, `class:"РегистрСведений"`, `periodicity`
(`nonperiodic`, `withinSecond`, `withinDay`, `withinMonth`, `withinQuarter`,
`withinYear`, `recorderPosition`), `writeMode` (`independent` или
`recorderSubordinate`), `periodField`, `keyFields`, `standardAttributes`,
`dimensions`, `resources` и `attributes`; коллекции полей всегда есть, даже
если пусты. `periodField` — поле стандартного реквизита `Период` с типом
ключа `dateTime` (значение — начало единицы периодичности); для
непериодического регистра — `null`. `keyFields` — имена полей полного ключа: все измерения,
затем `Период` для периодического; для подчинённого регистратору регистра —
`null`, потому что его ключ включает регистратора и не входит в срез записи.
`filterFields` — имена полей основного отбора, по которым платформа
штатно допускает равенство: измерения с `ОсновнойОтбор = Истина` и
`Период`, если у регистра включён `ОсновнойОтборПоПериоду`; коллекция
всегда есть и может быть пуста. Из неё наборная запись §5.11 принимает
непустой `filter`.
Это описание схемы, а не разрешение
записи: записываемыми в §5.10/§5.11 считаются независимый непериодический
или периодический (секунда/день/месяц/квартал/год) регистр и только
`resources`/`attributes`.
Поле — `{name, synonym, type:{types:[...]}}`.
Значения, менеджеры, запросы и строки/записи не читаются; схема не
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
    "fields": {"Наименование": "AIDW-переименован"}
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
и каталожных операций v2 не меняются. Изменение включено в текущую поставку; при обновлении
ранней версии проверьте необходимость реструктуризации и выполните
проверку и применение CFE в согласованной ИБ.

### 5.10. Записи регистров сведений: `information_register.record.create`/`update`/`delete` (прямой HTTP)

Три HTTP-only вида адресуют одну запись **независимого** регистра сведений
по полному типизированному ключу. Поддержаны непериодический регистр и
периодический с `Секунда`, `День`, `Месяц`, `Квартал` или `Год`. В
`info.operations`/`admission.operations` их нет (совместимость с Go);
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
  данных текущего сеанса (разделение/RLS); одинаковые видимые key и снимок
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
с периодичностью «День» на тестовой ИБ `8.3.27.2214` проверены preview без
записи, создание и изменение по полному ключу, конфликт устаревшего плана,
точный повтор, status/аудит и независимое чтение. `record.delete`, другие
периодичности, СУБД и многосеансовая конкурентность не проверялись.

### 5.11. Набор записей регистра сведений: `information_register.set.append`/`replace` (прямой HTTP)

Два HTTP-only вида изменяют **весь ограниченный набор** записей независимого
регистра сведений по явному отбору. В `info.operations`/`admission.operations`
их нет (совместимость с Go); объявление — `directHttp.informationRegisterSets`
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

Область читается и записывается в области данных текущего сеанса: RLS и
разделение данных применяет платформа, сервис не читает условие разделения,
не вводит отдельный guard и не доказывает полную видимость скрытых строк.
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

**Граница нативной проверки.** Для `КурсыВалют` на тестовой ИБ `8.3.27.2214`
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

### 5.12. Документы без проведения: `document.create`/`update`/`mark_deleted`/`delete` (прямой HTTP)

Четыре HTTP-only вида — `document.create`, `document.update`,
`document.mark_deleted`, `document.delete` — меняют документ обычной
записью: шапку и несколько табличных частей одной операцией. В
`info.operations`/`admission.operations` их нет (совместимость с Go);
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
  `Записать(РежимЗаписиДокумента.Запись)`. Режим `Запись` не проводит и не
  отменяет проведение; фактические `Проведен`/`ПометкаУдаления` обязаны
  совпасть с ожидаемыми, иначе операция отклоняется.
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

1. До резервации проверяются допуск, цель, права, живая схема и
   неизменяемый план; несовместимость — preflight `409 conflict`, операция
   остаётся `previewed`, idempotency-ключ не привязан.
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
блокировку; другой писатель не исключается. Разделение данных и RLS
применяет платформа; сервис не читает условие разделения и не вводит
отдельный guard. `mark_deleted` и `delete` проведённого документа
отклоняются: первый — из-за документированной неявной отмены проведения,
второй — потому что физическое удаление может убрать движения. На одной dev
тестовой ИБ `8.3.27.2214` прямым HTTP подтверждены create и точный replay,
update количества и шапки, append, update только шапки, replace и stale
conflict; итоговая запись оставлена непроведённой и непомеченной, а
независимое чтение совпало по ссылке, дате/номеру, флагам и составу строк.
Нативно не проверены `mark_deleted`/`delete`, empty replace (`rows:[]`),
несколько ТЧ одной операцией, другие документы, другие БД и конкурентность.
Native-кандидат в документации —
`Документ.СчетНаОплатуПоставщика`, ТЧ `Товары`; в Core его имени нет.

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
   Для `constant.set` и каталожных операций v2 схема и права цели новой
   мутации проверяются в транзакции резервации после token/key/TTL и до
   привязки ключа. Для типизированной константы ссылки и `expectedValue`
   проверяются на preview и в финале (§5.4); для v2 в финальной транзакции
   повторяются допуск, права и CAS (§5.8). Для остальных операций проверка
   допуска и прав цели на входе apply происходит до резервации. Для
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
   Точный
   повтор терминального исхода для константы и каталожных операций v2 не
   перечитывает живую схему цели (§5.4, §5.8); для записей регистра
   сохранённый результат тоже читается без живой схемы (§5.10).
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
  пакетной заменой ТЧ, API чтения или документным срезом §5.12.
  Обработчики и подписки активны: если они меняют ожидаемые строки, операция
  отклоняется. Конкурентный писатель, не соблюдающий блокировку, не исключён;
  остаточный риск принимает оператор. Номер строки — позиция на момент
  preview, а не постоянный идентификатор.
- **Документы без проведения: граница evidence.** Срез
  `document.create`/`update`/`mark_deleted`/`delete` (§5.12) нативно
  проверен на одной тестовой ИБ `8.3.27.2214`: прямым HTTP выполнены create
  и точный replay, update количества и шапки, append, update только шапки,
  replace и stale conflict; итоговая запись оставлена непроведённой и
  непомеченной, независимое чтение совпало по ссылке, дате/номеру, флагам и
  составу строк. Нативно не проверены `mark_deleted`/`delete`, empty replace
  (`rows:[]`), несколько ТЧ одной операцией, другие документы/БД и
  конкурентность. Поддержаны только шапка и колонки ТЧ, представимые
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
  создание и изменение по полному ключу дневного регистра (§5.10).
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
  соблюдающего ту же блокировку; RLS не «скрывается» и не доказывается без
  нативного прогона. Preview и apply работают в области данных текущего
  сеанса; одинаковые видимые key и снимок в разных сеансах не доказывают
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
  на тестовой ИБ (§5.11). Срез поддерживает только независимый регистр с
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
- **Схема не право.** Metadata GET не разрешает запись и не перечисляет
  изменяемые поля; лимит ответа 1 MiB — форма, не квота платформы.
  `platformVersion`/`compatibilityMode` — диагностика, не доказательство
  совместимости с целевой ИБ.
- **Граница нативной проверки типизации.** На тестовой ИБ не нашлось констант
  со ссылками на документы или ПВХ. Для составной константы `Булево|Строка`
  проверен выбор допустимого варианта на preview, но не запись. Недоступный
  по указанному типу UUID отклонён на preview; потеря доступности ссылки
  между preview и apply отдельно не воспроизводилась. Штатные обработчики
  и подписки БСП/БИТ продолжают работать.

## 9. Ссылки

- [Руководство для разработчика 1С](1C-DEVELOPER-GUIDE.md).
- [Договоры из PHP](PHP-CLIENT-GUIDE.md) и [договоры из Python](PYTHON-CLIENT-GUIDE.md).
- [Описание поставки](../README.md).
