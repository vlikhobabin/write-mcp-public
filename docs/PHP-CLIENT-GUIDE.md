# AIDataWrite — HTTP-клиент на PHP

Пример обращается напрямую к HTTP-сервису 1С. Нужны PHP 8.0+ с расширением
`curl` и согласованная тестовая публикация HTTPS. Быстрый старт создаёт
договор и дописывает строки; тот же клиент работает с другими формами
preview текущих исходников. Возможности активной сборки проверяйте отдельно:
[границы проверок](1C-DEVELOPER-GUIDE.md#какую-сборку-описывает-руководство).

## 1. Подготовьте данные и доступ

Из [быстрого старта 1С](1C-DEVELOPER-GUIDE.md#договоры-контрагентов-запросы-для-обоих-примеров)
возьмите `create.json` и `row-1.json`. Подставьте ссылки той же тестовой ИБ,
уникальное тестовое имя и подходящие поля. `reference` для строки заполните
**после** создания договора; не выбирайте рабочий договор для проверки.
Проверьте `/ping/`, нужное объявление в `/info/` → `directHttp` и
[схему метаданных](1C-DEVELOPER-GUIDE.md#первый-запрос-и-диагностика). Описание
схемы не читает данные и не разрешает запись.

```bash
export AIDW_BASE='https://1c.example/demo/hs/ai-data-write'
export AIDW_USER='<пользователь ИБ>'
read -rs -p 'Пароль 1С: ' AIDW_PASSWORD; printf '\n'
export AIDW_PASSWORD
```

В приложении получайте пароль из защищённого хранилища. Не храните его в
коде, JSON или истории команд. Пример проверяет TLS, запрещает редиректы и
env-proxy и не повторяет HTTP-запросы автоматически. План и результат могут
содержать бизнес-значения: используйте приватный терминал, не общий лог.

## 2. Сохраните клиент как `contract.php`

Команда без `--apply` только показывает план (служебная запись preview
сохраняется). `--apply` получает **свежий** preview, выводит проверяемый
план и ждёт ввода `APPLY`. Непустой `skipped` останавливает запись. Перед
отправкой сохраните показанный `operationId`; токен и ключ не выводятся.

```php
<?php
declare(strict_types=1);

final class ApiError extends RuntimeException {}

function show(object $doc): void
{
    echo json_encode($doc, JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE | JSON_PRETTY_PRINT), PHP_EOL;
}

function isUuid(mixed $value): bool
{
    return is_string($value) && preg_match('/\A[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}\z/', $value) === 1;
}

function callApi(string $path, ?string $body = null): object
{
    $base = rtrim((string) getenv('AIDW_BASE'), '/');
    $parts = parse_url($base);
    $user = (string) getenv('AIDW_USER');
    $password = (string) getenv('AIDW_PASSWORD');
    if (!is_array($parts) || ($parts['scheme'] ?? '') !== 'https' || empty($parts['host'])
        || !str_ends_with($parts['path'] ?? '', '/hs/ai-data-write')
        || array_intersect(['user', 'pass', 'query', 'fragment'], array_keys($parts))
        || $user === '' || $password === '' || str_contains($user, ':')) {
        throw new ApiError('Настройте HTTPS AIDW_BASE, AIDW_USER и AIDW_PASSWORD.');
    }
    $ch = curl_init($base . $path);
    if ($ch === false) {
        throw new ApiError('Не удалось создать HTTP-клиент.');
    }
    $headers = ['Accept: application/json'];
    $options = [
        CURLOPT_RETURNTRANSFER => true, CURLOPT_FOLLOWLOCATION => false,
        CURLOPT_PROXY => '',
        CURLOPT_HTTPAUTH => CURLAUTH_BASIC, CURLOPT_USERNAME => $user,
        CURLOPT_PASSWORD => $password, CURLOPT_CONNECTTIMEOUT => 10,
        CURLOPT_TIMEOUT => 60, CURLOPT_SSL_VERIFYPEER => true, CURLOPT_SSL_VERIFYHOST => 2,
    ];
    if ($body !== null) {
        $headers[] = 'Content-Type: application/json; charset=utf-8';
        $options[CURLOPT_POST] = true;
        $options[CURLOPT_POSTFIELDS] = $body;
    }
    $options[CURLOPT_HTTPHEADER] = $headers;
    if (!curl_setopt_array($ch, $options)) {
        throw new ApiError('Не удалось настроить HTTP-клиент.');
    }
    $raw = curl_exec($ch);
    $http = (int) curl_getinfo($ch, CURLINFO_RESPONSE_CODE);
    if (!is_string($raw)) {
        throw new ApiError('Сетевая ошибка (curl ' . curl_errno($ch) . ').');
    }
    if (strlen($raw) > 1_048_576) {
        throw new ApiError("HTTP $http: превышен предел ответа.");
    }
    try {
        $doc = json_decode($raw, false, 512, JSON_THROW_ON_ERROR);
    } catch (JsonException) {
        throw new ApiError("HTTP $http: ответ не JSON.");
    }
    if (!is_object($doc)) {
        throw new ApiError("HTTP $http: ответ не JSON-объект.");
    }
    if ($http !== 200 || ($doc->success ?? false) !== true) {
        $code = $doc->error->code ?? $doc->code ?? '';
        if (!is_string($code) || preg_match('/\A[a-z_]{1,48}\z/', $code) !== 1) {
            $code = 'unexpected_response';
        }
        throw new ApiError("HTTP $http: $code.");
    }
    return $doc;
}

function getStatus(string $op): object
{
    if (!isUuid($op)) {
        throw new ApiError('Нужен канонический UUID операции, не UUID объекта.');
    }
    $doc = callApi('/v1/operations/' . $op . '/');
    if (($doc->operationId ?? null) !== $op || ($doc->schemaVersion ?? null) !== 1) {
        throw new ApiError('Неожиданный ответ status.');
    }
    return $doc;
}

function committed(object $doc, string $op, string $kind, int $version, string $target): bool
{
    return ($doc->operationId ?? null) === $op && ($doc->operationKind ?? null) === $kind
        && ($doc->schemaVersion ?? null) === 1 && ($doc->descriptorVersion ?? null) === $version
        && ($doc->status ?? null) === 'applied' && ($doc->final ?? false) === true
        && ($doc->mutation ?? null) === 'committed'
        && ($doc->audit->outcome ?? null) === 'applied' && ($doc->result->target ?? null) === $target;
}

function canonical(mixed $value): mixed
{
    if (is_object($value)) {
        $fields = get_object_vars($value);
        ksort($fields, SORT_STRING);
        return (object) array_map('canonical', $fields);
    }
    return is_array($value) ? array_map('canonical', $value) : $value;
}

function sameJson(mixed $left, mixed $right): bool
{
    return json_encode(canonical($left), JSON_THROW_ON_ERROR | JSON_PRESERVE_ZERO_FRACTION)
        === json_encode(canonical($right), JSON_THROW_ON_ERROR | JSON_PRESERVE_ZERO_FRACTION);
}

try {
    if ($argc === 3 && $argv[1] === '--status') {
        show(getStatus($argv[2]));
        exit(0); // GET успешен; это не подтверждение мутации
    }
    if ($argc < 2 || $argc > 3 || str_starts_with($argv[1], '--')
        || ($argc === 3 && $argv[2] !== '--apply')) {
        throw new ApiError('Использование: php contract.php файл.json [--apply] или --status UUID');
    }

    $body = @file_get_contents($argv[1]);
    if (!is_string($body)) {
        throw new ApiError('Не удалось открыть JSON-файл.');
    }
    $request = json_decode($body, false, 512, JSON_THROW_ON_ERROR);
    $kind = $request->operationKind ?? null;
    $target = $request->parameters->target ?? null;
    $version = $request->descriptorVersion ?? 1;
    if (($request->schemaVersion ?? null) !== 1 || !is_object($request->parameters ?? null)
        || !is_string($kind) || $kind === '' || !is_string($target) || $target === '') {
        throw new ApiError('Ожидался JSON preview с schemaVersion: 1, operationKind и parameters.target.');
    }

    $preview = callApi('/v1/operations/preview/', $body); // UTF-8 JSON без преобразований
    $op = $preview->operationId ?? null;
    $token = $preview->previewToken ?? null;
    $plan = $preview->plan ?? null;
    if (!isUuid($op) || !is_string($token) || $token === ''
        || ($preview->status ?? null) !== 'previewed' || ($preview->schemaVersion ?? null) !== 1
        || ($preview->operationKind ?? null) !== $kind || ($preview->descriptorVersion ?? null) !== $version
        || !is_object($plan) || ($plan->target ?? null) !== $target
        || ($plan->mode ?? null) !== ($request->parameters->mode ?? 'ordinary')) {
        throw new ApiError('Получен неожиданный план; apply не вызван.');
    }
    show($plan);
    if ($argc === 2) {
        exit(0);
    }
    if (!empty($plan->skipped)) {
        throw new ApiError('Есть пропущенные поля; apply не вызван.');
    }
    fwrite(STDERR, 'Сверьте цель, предусловия и изменения. Для записи введите APPLY: ');
    if (trim((string) fgets(STDIN)) !== 'APPLY') {
        exit(0);
    }

    $body = json_encode([
        'schemaVersion' => 1, 'operationId' => $op, 'previewToken' => $token,
        'idempotencyKey' => bin2hex(random_bytes(16)),
    ], JSON_THROW_ON_ERROR);
    fwrite(STDERR, "Сохраните operationId: $op\n");
    $applied = null;
    try {
        $applied = callApi('/v1/operations/apply/', $body); // ровно один POST
    } catch (ApiError $e) {
        fwrite(STDERR, 'Apply: ' . $e->getMessage() . " Проверяем только GET status.\n");
    }
    try {
        $status = getStatus($op);
        show($status);
        if (!committed($status, $op, $kind, $version, $target)) {
            throw new ApiError('Сохранённый applied/committed не подтверждён.');
        }
        if ($applied !== null && (!committed($applied, $op, $kind, $version, $target)
            || !sameJson($applied->result, $status->result) || !sameJson($applied->audit, $status->audit))) {
            throw new ApiError('Расхождение apply и status.');
        }
    } catch (Throwable $e) {
        fwrite(STDERR, "Не повторяйте apply. Используйте --status $op и независимое чтение.\n");
        throw $e;
    }
} catch (ApiError $e) {
    fwrite(STDERR, $e->getMessage() . PHP_EOL);
    exit(1);
} catch (Throwable) {
    fwrite(STDERR, "Проверьте настройки, наличие PHP cURL, JSON-файл и интерактивный ввод.\n");
    exit(1);
}
```

## 3. Быстрый старт: договор и строки

```bash
php contract.php create.json          # только preview
php contract.php create.json --apply  # свежий preview, затем ручное APPLY
```

После `applied/committed` скопируйте возвращённый `result.reference` целиком в
`row-1.json` → `parameters.reference`. Убедитесь, что это ссылка нового
договора, владелец верен, а `бит_СтатьиОборотов` пуста. Затем:

```bash
php contract.php row-1.json --apply
```

Сверьте `result.rowNumber`, ссылку и ТЧ, а затем саму строку
[независимым запросом](1C-DEVELOPER-GUIDE.md#независимая-сверка). Для второй
строки сделайте `row-2.json` на ту же ссылку с другой подходящей парой
направления и статьи. `php contract.php row-2.json --apply` выполняйте
только после проверки первой. Это самостоятельные операции, не одна
транзакция: отказ второй строки не откатывает первую или договор.

## 4. Другие операции с тем же клиентом

Из [канонических шаблонов 1С](1C-DEVELOPER-GUIDE.md#другие-формы-preview)
скопируйте **один** нужный JSON-блок в одноимённый UTF-8 файл. После сверки
метаданных замените синтетические значения и запустите, например,
`php contract.php accumulation.json` только для preview. Добавляйте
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

Ниже — два самостоятельных тела preview, сгенерированных PHP: имя папки
с V2 и обычная запись документа с добавлением строки. Это лишь запись
синтетических шаблонов **в локальные файлы**, не запрос к 1С.

```php
<?php
function savePreview(string $name, string $kind, array $params, array $extra = []): void
{
    $request = ['schemaVersion' => 1, 'operationKind' => $kind, 'parameters' => $params] + $extra;
    if (file_put_contents($name, json_encode(
        $request, JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE | JSON_PRETTY_PRINT
    )) === false) {
        throw new RuntimeException('Не удалось сохранить шаблон.');
    }
}

savePreview('group-v2.json', 'catalog.group.update', [
    'target' => 'Справочник.ПримерПартнеры',
    'reference' => ['type' => 'СправочникСсылка.ПримерПартнеры', 'value' => '11111111-1111-4111-8111-111111111111'],
    'fields' => ['Наименование' => 'Тестовая папка — новое имя'],
], ['descriptorVersion' => 2]);
savePreview('document-add-row.json', 'document.update', [
    'target' => 'Документ.ПримерЗаявка', 'mode' => 'ordinary',
    'reference' => ['type' => 'ДокументСсылка.ПримерЗаявка', 'value' => '33333333-3333-4333-8333-333333333333'],
    'tabularSections' => [[
        'name' => 'Позиции', 'action' => 'append',
        'rows' => [['fields' => ['Количество' => ['type' => 'Число', 'value' => '2.5']]]],
    ]],
]);
```

Числовая `descriptorVersion: 2` — в корне preview только для шести видов
каталожного update/mark/delete; для остальных версия неявная. `ordinary`
у документа обязателен; `append` не принимает selector, а `replace` с
`rows: []` очищает ТЧ. `"2.5"` остаётся строкой: не приводите типизированный
decimal к `float` и не включайте `JSON_NUMERIC_CHECK`. При сборке JSON
в PHP `[]` — пустой список (`records`, `rows`, сторона субконто); если схеме
нужен пустой **объект**, используйте `(object) []`, не пустой список. Не
меняйте `ordinary` на `load` после отказа.

## 5. Если ответ на apply неясен

После apply скрипт делает GET, в том числе при `409`, ошибке транспорта или
невалидном ответе. Таймаут не прекращает работу сервера. Для дальнейшей
сверки запустите **только GET** той же учётной записью:

```bash
php contract.php --status '<operationId из вывода>'
```

`previewed`/`in_progress` — не финал; `failed` означает подтверждённый откат,
`expired` — применение не принято, `unknown` — не успех и не откат.
`applied`/`committed` с результатом и аудитом — сохранённый результат операции,
не текущее состояние цели. Проверьте его
[независимым чтением](1C-DEVELOPER-GUIDE.md#что-читать-до-и-после-записи).
Не повторяйте apply и не запускайте сценарий заново для выяснения исхода.
После работы выполните `unset AIDW_PASSWORD`. См.
[контракт lifecycle](HTTP-API.md#7-preview--apply--status).
