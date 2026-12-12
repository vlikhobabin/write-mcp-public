# AIDataWrite 0.6.0 и Write MCP для 1С

**Предварительная поставка, не для production.** `AIDataWrite` — расширение
1С:Предприятия. Оно готовит план без записи, применяет подтверждённое
изменение отдельным запросом и сохраняет результат для проверки статуса.

## Два способа подключения

1. **Прямой HTTP.** Установите и опубликуйте расширение по
   [руководству 1С](docs/1C-DEVELOPER-GUIDE.md). Вызывайте его своим
   HTTP-клиентом — MCP, COM и клиент 1С не нужны. Маршруты, форматы и срезы
   записи описаны в [HTTP API](docs/HTTP-API.md) и
   [сводной матрице](docs/HTTP-API.md#520-сводная-матрица-прямого-http).
   Сверьте возможности конкретной публикации по `info.directHttp`.
2. **Самостоятельный MCP по stdio.** Используйте ту же публикацию
   `AIDataWrite`. Настройте MCP-клиент запускать локальный Go-бинарник без
   аргументов и передайте настройки через окружение. Suite не нужен.
   [Руководство MCP](docs/MCP-TOOLS.md) показывает конфигурацию,
   `preview_write` → `apply_write` → `get_write_operation` и ограничения.
   Сверьте формы по `mcpSupport`; локальный apply по умолчанию выключен.

## Документация

Примеры прямого HTTP: [1С](docs/1C-DEVELOPER-GUIDE.md#другие-формы-preview),
[PHP](docs/PHP-CLIENT-GUIDE.md#4-другие-операции-с-тем-же-клиентом),
[Python](docs/PYTHON-CLIENT-GUIDE.md#4-другие-операции-с-тем-же-клиентом).
[Идентичности расширения](extensions/http-write/src/IDENTITIES.md) перечисляют UUID объектов и типов.

Word-копии: [1С](docs/1c-developer-guide-ru.docx),
[HTTP API](docs/http-api-ru.docx), [PHP](docs/php-client-guide-ru.docx),
[Python](docs/python-client-guide-ru.docx), [README](docs/readme-ru.docx),
[идентичности](docs/identities-ru.docx), [MCP](docs/mcp-tools-ru.docx).

## Сборка и проверка

Выберите **один** CFE по режиму интерфейса целевой конфигурации:

| Режим интерфейса | Файл | SHA-256 |
|---|---|---|
| `TaxiEnableVersion8_2` (вариант БИТ.Финанс) | `AIDataWrite-BitFinance.cfe` | `c165504d6c5c11cdea15eb855799ece700d521bb6ea1fc65ca069f5d8eeaa4ee` |
| `Taxi` (чистое Такси) | `AIDataWrite-Taxi.cfe` | `e18b69ad40bb42984259e2b306d532e52695c5b35c18167e5d3b3b00ba68793b` |

Скачайте выбранный файл из [релиза v0.6.0](https://github.com/vlikhobabin/write-mcp-public/releases/tag/v0.6.0). Там же находятся
`write-mcp-for-1c-linux-amd64`, `write-mcp-for-1c-windows-amd64.exe` и `SHA256SUMS`.
Для полного комплекта на Linux выполните `sha256sum -c SHA256SUMS`; для
отдельных файлов сравните хеши с соответствующими строками. Перед установкой
проверьте применимость выбранного CFE на целевой версии платформы.

Канонические исходники обоих вариантов — [Designer XML/BSL](extensions/http-write/src).
Для БИТ.Финанс используйте их без изменения; для Taxi во временной копии
этого же дерева замените в `Configuration.xml` только
`<InterfaceCompatibilityMode>TaxiEnableVersion8_2</InterfaceCompatibilityMode>`
на `<InterfaceCompatibilityMode>Taxi</InterfaceCompatibilityMode>`, затем
загрузите XML и сохраните CFE средствами платформы. Это способ подготовки
варианта, а не обещание побайтовой воспроизводимости CFE.
В дереве также есть [Go-модуль](go), Markdown и Word. Собранные файлы
находятся только в релизе.

Срезы проверялись на разных локальных сборках 1С 8.3.27.2214 и выбранных
целях; это не полная приёмка. См.
[границы проверок](docs/1C-DEVELOPER-GUIDE.md#какую-сборку-описывает-руководство).
Не переносите этот контракт на прежние CFE. Windows-бинарник
кросс-компилируется; это не подтверждает запуск на Windows.

Используйте HTTPS и явно назначайте `AIR_WriteOperator` только именованному
пользователю публикации. Это допуск `extension_operator_role`, а не прямые права
на данные или администрирование; одной транспортной роли `AIR_HTTPWrite` с `Use`
или полноправности недостаточно. В делегированной операции права и RLS вызывающего
не ограничивают доступ к цели: preview и точные снимки могут вернуть данные,
недоступные напрямую. Штатные обработчики и подписки не обходятся — проверьте
план и их эффекты на тестовой ИБ. При таймауте сначала запросите статус,
не повторяйте запись автоматически.

Лицензия: [MIT](LICENSE). [Уведомления о лицензиях зависимостей Go](go/THIRD-PARTY-NOTICES.txt).
