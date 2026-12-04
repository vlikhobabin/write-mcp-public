# AIDataWrite 0.2.0 — договоры контрагентов из PHP

Пример обращается напрямую к HTTP-сервису 1С. Нужны PHP 8.0+ с `curl`,
согласованная тестовая публикация HTTPS и учётная запись ИБ с нужными
правами. MCP, Composer и PHP-библиотека для 1С не нужны.

## 1. Подготовьте данные и доступ

В [руководстве 1С](1C-DEVELOPER-GUIDE.md#договоры-контрагентов-запросы-для-обоих-примеров)
возьмите JSON-шаблоны `create.json` и `row-1.json`. Подставьте существующие
UUID текущей ИБ, уникальное тестовое имя, подходящие вид договора, дату и
статью оборотов. `reference` в строке заполните **после** создания договора.
Не выбирайте рабочий договор для проверки. Настройте доступ:

```bash
export AIDW_BASE='https://1c.example/demo/hs/ai-data-write'
export AIDW_USER='<пользователь ИБ>'
read -rs -p 'Пароль 1С: ' AIDW_PASSWORD; printf '\n'
export AIDW_PASSWORD
```

Для приложения берите пароль из защищённого хранилища. Не храните его в
коде или JSON. Проверьте `/ping/`, `/info/` и схему по
[руководству 1С](1C-DEVELOPER-GUIDE.md#первый-запрос-и-диагностика).

## 2. Сохраните пример как `contract.php`

Скрипт обрабатывает **один** файл за запуск. Без `--apply` он только создаёт
служебный план и показывает его. В режиме записи он получает свежий план,
показывает его и ждёт ввода `APPLY`. Храните вывод плана в защищённом сеансе:
он содержит бизнес-значения. Запись не выполняется при непустом `skipped`.

```php
<?php
declare(strict_types=1);

function callApi(string $path, ?array $payload = null): array
{
    $base = rtrim((string) getenv('AIDW_BASE'), '/');
    $parts = parse_url($base);
    $user = getenv('AIDW_USER');
    $password = getenv('AIDW_PASSWORD');
    if (($parts['scheme'] ?? '') !== 'https' || empty($parts['host'])
        || !str_ends_with($parts['path'] ?? '', '/hs/ai-data-write')
        || array_intersect(['user', 'pass', 'query', 'fragment'], array_keys($parts))
        || $user === false || $user === '' || $password === false || $password === '') {
        throw new RuntimeException('Настройте HTTPS AIDW_BASE, AIDW_USER и AIDW_PASSWORD.');
    }
    $ch = curl_init($base . $path);
    $headers = ['Accept: application/json'];
    curl_setopt_array($ch, [
        CURLOPT_RETURNTRANSFER => true, CURLOPT_FOLLOWLOCATION => false,
        CURLOPT_HTTPAUTH => CURLAUTH_BASIC, CURLOPT_USERNAME => $user,
        CURLOPT_PASSWORD => $password, CURLOPT_CONNECTTIMEOUT => 10,
        CURLOPT_TIMEOUT => 60, CURLOPT_SSL_VERIFYPEER => true, CURLOPT_SSL_VERIFYHOST => 2,
    ]);
    if ($payload !== null) {
        $headers[] = 'Content-Type: application/json; charset=utf-8';
        curl_setopt($ch, CURLOPT_POST, true);
        curl_setopt($ch, CURLOPT_POSTFIELDS, json_encode($payload, JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE));
    }
    curl_setopt($ch, CURLOPT_HTTPHEADER, $headers);
    $raw = curl_exec($ch);
    $http = (int) curl_getinfo($ch, CURLINFO_RESPONSE_CODE);
    if (!is_string($raw)) {
        throw new RuntimeException('Сетевая ошибка (curl ' . curl_errno($ch) . ').');
    }
    try {
        $doc = json_decode($raw, true, 512, JSON_THROW_ON_ERROR);
    } catch (JsonException) {
        throw new RuntimeException("HTTP $http: ответ не JSON.");
    }
    if (!is_array($doc) || $http !== 200 || ($doc['success'] ?? false) !== true) {
        $code = $doc['error']['code'] ?? $doc['code'] ?? 'unexpected_response';
        throw new RuntimeException("HTTP $http: $code.");
    }
    return $doc;
}

function committed(array $doc, string $op, string $kind): bool
{
    return ($doc['operationId'] ?? null) === $op && ($doc['operationKind'] ?? null) === $kind
        && ($doc['status'] ?? null) === 'applied' && ($doc['final'] ?? false) === true
        && ($doc['mutation'] ?? null) === 'committed'
        && ($doc['audit']['outcome'] ?? null) === 'applied' && is_array($doc['result'] ?? null);
}

function canonical(mixed $value): mixed
{
    if (is_array($value)) {
        // Сравниваем ключи объектов независимо от порядка, индексы списков не меняем.
        ksort($value);
        return array_map('canonical', $value);
    }
    return $value;
}

function isUuid(mixed $value): bool
{
    return is_string($value) && preg_match('/\A[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}\z/', $value) === 1;
}

$recovery = null;
try {
    if ($argc < 2 || $argc > 3 || ($argc === 3 && $argv[2] !== '--apply')) {
        throw new RuntimeException('Использование: php contract.php файл.json [--apply]');
    }
    $request = json_decode((string) file_get_contents($argv[1]), true, 512, JSON_THROW_ON_ERROR);
    $kind = $request['operationKind'] ?? '';
    $p = $request['parameters'] ?? [];
    $target = 'Справочник.ДоговорыКонтрагентов';
    if (($p['target'] ?? '') !== $target || !in_array($kind, ['object.create', 'catalog.row.add'], true)
        || ($kind === 'object.create' && (($p['mode'] ?? '') !== 'ordinary' || ($p['objectKind'] ?? '') !== 'element'))
        || ($kind === 'catalog.row.add' && ($p['tabularSection'] ?? '') !== 'бит_СтатьиОборотов')) {
        throw new RuntimeException('Допустимо только создание договора в ordinary или добавление строки бит_СтатьиОборотов.');
    }
    $preview = callApi('/v1/operations/preview/', $request);
    $op = $preview['operationId'] ?? '';
    $token = $preview['previewToken'] ?? '';
    $plan = $preview['plan'] ?? [];
    if (!isUuid($op) || !is_string($token) || $token === '' || ($preview['status'] ?? '') !== 'previewed'
        || ($preview['operationKind'] ?? '') !== $kind || ($plan['target'] ?? '') !== $target
        || ($plan['mode'] ?? '') !== 'ordinary'
        || ($kind === 'catalog.row.add'
            && (canonical($plan['precondition']['reference'] ?? null) !== canonical($p['reference'] ?? null)
                || ($plan['precondition']['tabularSection'] ?? null) !== $p['tabularSection']))) {
        throw new RuntimeException('Получен неожиданный план; записи нет.');
    }
    echo json_encode($plan, JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE | JSON_PRETTY_PRINT), PHP_EOL;
    if ($argc === 2) {
        exit(0);
    }
    if (!empty($plan['skipped'])) {
        throw new RuntimeException('Есть пропущенные поля. Проверьте запрос; apply не вызван.');
    }
    fwrite(STDERR, 'Проверьте цель, значения и ссылку плана. Для записи введите APPLY: ');
    if (trim((string) fgets(STDIN)) !== 'APPLY') {
        exit(0);
    }
    $recovery = '/v1/operations/' . $op . '/';
    fwrite(STDERR, "Сохраните ссылку для сверки статуса: $recovery\n");
    $applied = callApi('/v1/operations/apply/', [
        'schemaVersion' => 1, 'operationId' => $op, 'previewToken' => $token,
        'idempotencyKey' => bin2hex(random_bytes(16)),
    ]);
    $status = callApi($recovery);
    if (!committed($applied, $op, $kind) || !committed($status, $op, $kind)
        || canonical($applied['result']) !== canonical($status['result'])
        || canonical($applied['audit']) !== canonical($status['audit'])) {
        throw new RuntimeException('Запись и сохранённый результат не подтверждены.');
    }
    $result = $status['result'];
    $ref = $result['reference'] ?? [];
    $row = $result['rowNumber'] ?? null;
    if (($result['target'] ?? '') !== $target
        || ($ref['type'] ?? '') !== 'СправочникСсылка.ДоговорыКонтрагентов' || !isUuid($ref['value'] ?? null)
        || ($kind === 'catalog.row.add' && (canonical($ref) !== canonical($p['reference'])
            || ($result['tabularSection'] ?? '') !== $p['tabularSection'] || !is_int($row) || $row < 1))) {
        throw new RuntimeException('Неожиданная ссылка, табличная часть или номер строки в результате.');
    }
    $summary = ['operationId' => $op, 'status' => 'applied', 'mutation' => 'committed', 'reference' => $ref];
    if ($kind === 'catalog.row.add') {
        $summary['rowNumber'] = $row;
    }
    echo json_encode($summary, JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE), PHP_EOL;
} catch (Throwable $e) {
    fwrite(STDERR, $e->getMessage() . PHP_EOL);
    if ($recovery !== null) {
        fwrite(STDERR, "Не повторяйте apply. Сначала GET $recovery тем же пользователем и независимое чтение.\n");
    }
    exit(1);
}
```

## 3. Создайте договор и добавьте строки

```bash
php contract.php create.json          # без записи целевого объекта
php contract.php create.json --apply  # свежий preview, затем ручное APPLY
```

После `applied/committed` подставьте возвращённый `reference` целиком в
`row-1.json` → `parameters.reference`. Независимо проверьте владельца нового
договора и что `бит_СтатьиОборотов` пуста. Затем:

```bash
php contract.php row-1.json --apply
```

Сверьте строку №1 [независимым запросом](1C-DEVELOPER-GUIDE.md#независимая-сверка).
Если нужна вторая строка, скопируйте **шаблон запроса**, а не договор, в
`row-2.json`: тот же новый `reference`, другая подходящая пара направления и
статьи. Выполните `php contract.php row-2.json --apply` и сверьте обе строки.
Каждый вызов имеет отдельный план и ключ; сценарий не атомарен целиком.

Если apply вернул ошибку, таймаут или неизвестный исход, сохраните путь
операции из вывода. Запросите статус той же учётной записью:

```bash
curl --silent --show-error --user "$AIDW_USER" \
  "$AIDW_BASE/v1/operations/<operationId>/"
```

Уточните состояние через независимое чтение; не запускайте скрипт повторно
для выяснения исхода и не продолжайте следующую запись без подтверждения.
После работы выполните `unset AIDW_PASSWORD`. См. [статусы и дедупликацию](HTTP-API.md#7-preview--apply--status).
