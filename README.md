# AIDataWrite 0.5.0 и Write MCP для 1С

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

- [Релиз v0.5.0](https://github.com/vlikhobabin/write-mcp-public/releases/tag/v0.5.0): `AIDataWrite.cfe`,
  `write-mcp-for-1c-linux-amd64`, `write-mcp-for-1c-windows-amd64.exe`,
  `SHA256SUMS`. На Linux для полного комплекта выполните `sha256sum -c SHA256SUMS`;
  если скачали только нужные файлы, сверьте их хеши со своими строками.
- SHA-256 `AIDataWrite.cfe`: `f3aca74d8d32996b6192fec368f8511a8c4cf8b37e7486aac070239b09773223`.
- В дереве — [Designer XML/BSL](extensions/http-write/src), [Go-модуль](go),
  Markdown и Word. Собранные файлы находятся только в релизе.

Срезы проверялись на разных локальных сборках 1С 8.3.27.2214 и выбранных
целях; это не полная приёмка. См.
[границы проверок](docs/1C-DEVELOPER-GUIDE.md#какую-сборку-описывает-руководство).
Не переносите этот контракт на прежние CFE. Windows-бинарник
кросс-компилируется; это не подтверждает запуск на Windows.

Используйте HTTPS и именованного полноправного пользователя БСП; `Use`
не заменяет допуск сервера. Проверяйте план и штатные обработчики на тестовой
ИБ. При таймауте сначала запросите статус, не повторяйте запись автоматически.

Лицензия: [MIT](LICENSE). [Уведомления о лицензиях зависимостей Go](go/THIRD-PARTY-NOTICES.txt).
