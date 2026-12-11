////////////////////////////////////////////////////////////////////////////////
// Модуль объекта справочника AIR_WriteOperation расширения AIDataWrite.
//
// Назначение: защищённая запись плана preview и служебных переходов apply.
// Новую запись сервис создаёт штатно; существующую запись обычной записью
// изменить нельзя. Только явно помеченный сервисный переход
// (ДополнительныеСвойства.AIR_WriteStateTransition = "service") допускает
// разрешённые переходы:
//   previewed   -> in_progress | expired
//   in_progress -> applied | failed | unknown
// Неизменяемые поля плана/идентичности при этом сверяются с сохранённой
// записью. Формы, команды, права и удаление здесь не реализуются.
//
// Это защита от обычной записи объекта (включая администратора с правом
// записи), но не от конфигуратора и не от суперадминистратора вне API.
////////////////////////////////////////////////////////////////////////////////

Процедура ПередЗаписью(Отказ)

	Если ЭтоНовый() Тогда
		Возврат;
	КонецЕсли;

	Если Не ЭтоСлужебныйПереход() Тогда
		Отказ = Истина;
		Возврат;
	КонецЕсли;

	Сохранённая = Ссылка.ПолучитьОбъект();
	Если Сохранённая = Неопределено Тогда
		Отказ = Истина;
		Возврат;
	КонецЕсли;

	Если ПоляИдентичностиИзменены(Сохранённая) Тогда
		Отказ = Истина;
		Возврат;
	КонецЕсли;

	Если Не ПереходДопустим(Сохранённая) Тогда
		Отказ = Истина;
	КонецЕсли;

КонецПроцедуры

Функция ЭтоСлужебныйПереход()

	Пометка = Неопределено;
	Если Не ДополнительныеСвойства.Свойство("AIR_WriteStateTransition", Пометка) Тогда
		Возврат Ложь;
	КонецЕсли;

	Возврат ТипЗнч(Пометка) = Тип("Строка") И Пометка = "service";

КонецФункции

Функция ПоляИдентичностиИзменены(Сохранённая)

	Если Не AIR_WriteCore.СтрокиСовпадаютТочно(Код, Сохранённая.Код) Тогда
		Возврат Истина;
	КонецЕсли;
	Если Не AIR_WriteCore.СтрокиСовпадаютТочно(OperationKind, Сохранённая.OperationKind) Тогда
		Возврат Истина;
	КонецЕсли;
	Если DescriptorVersion <> Сохранённая.DescriptorVersion Тогда
		Возврат Истина;
	КонецЕсли;
	Если Не AIR_WriteCore.СтрокиСовпадаютТочно(Target, Сохранённая.Target) Тогда
		Возврат Истина;
	КонецЕсли;
	Если Не AIR_WriteCore.СтрокиСовпадаютТочно(UserUuid, Сохранённая.UserUuid) Тогда
		Возврат Истина;
	КонецЕсли;
	Если Не AIR_WriteCore.СтрокиСовпадаютТочно(Actor, Сохранённая.Actor) Тогда
		Возврат Истина;
	КонецЕсли;
	Если Не AIR_WriteCore.СтрокиСовпадаютТочно(Plan, Сохранённая.Plan) Тогда
		Возврат Истина;
	КонецЕсли;
	Если Не AIR_WriteCore.СтрокиСовпадаютТочно(PreconditionValue, Сохранённая.PreconditionValue) Тогда
		Возврат Истина;
	КонецЕсли;
	Если Не AIR_WriteCore.СтрокиСовпадаютТочно(ChangeValue, Сохранённая.ChangeValue) Тогда
		Возврат Истина;
	КонецЕсли;
	Если Не AIR_WriteCore.СтрокиСовпадаютТочно(PostconditionValue, Сохранённая.PostconditionValue) Тогда
		Возврат Истина;
	КонецЕсли;
	Если Не AIR_WriteCore.СтрокиСовпадаютТочно(RequestHash, Сохранённая.RequestHash) Тогда
		Возврат Истина;
	КонецЕсли;
	Если Не AIR_WriteCore.СтрокиСовпадаютТочно(TokenHash, Сохранённая.TokenHash) Тогда
		Возврат Истина;
	КонецЕсли;
	Если CreatedAt <> Сохранённая.CreatedAt ИЛИ ExpiresAt <> Сохранённая.ExpiresAt Тогда
		Возврат Истина;
	КонецЕсли;
	Если Не AIR_WriteCore.СтрокиСовпадаютТочно(CorrelationId, Сохранённая.CorrelationId) Тогда
		Возврат Истина;
	КонецЕсли;

	Возврат Ложь;

КонецФункции

Функция ПереходДопустим(Сохранённая)

	Если Сохранённая.Status = "previewed" Тогда
		Если Status = "in_progress" Тогда
			Возврат РезервацияКорректна();
		ИначеЕсли Status = "expired" Тогда
			Возврат ИстечениеКорректно();
		КонецЕсли;
		Возврат Ложь;
	КонецЕсли;

	Если Сохранённая.Status = "in_progress" Тогда
		Если Status = "applied" Тогда
			Возврат ПрименениеКорректно();
		ИначеЕсли Status = "failed" Тогда
			Возврат НеуспехКорректен();
		ИначеЕсли Status = "unknown" Тогда
			Возврат НеизвестностьКорректна();
		КонецЕсли;
		Возврат Ложь;
	КонецЕсли;

	// applied/failed/unknown/expired терминальны и не перезаписываются.
	Возврат Ложь;

КонецФункции

Функция РезервацияКорректна()

	Возврат AcceptedAt <> Дата(1, 1, 1)
		И ApplyRequestHash <> ""
		И ApplyCorrelationId <> ""
		И IdempotencyKeyHash <> ""
		И Outcome = ""
		И ErrorCode = ""
		И Result = ""
		И ResultValueHash = ""
		И ResultReference = ""
		И TerminalHTTPStatus = 0;

КонецФункции

Функция ИстечениеКорректно()

	Возврат AcceptedAt = Дата(1, 1, 1)
		И Outcome = "expired"
		И ErrorCode = "preview_expired"
		И TerminalHTTPStatus = 409
		И Result = ""
		И ResultReference = "";

КонецФункции

Функция ПрименениеКорректно()

	// У записи регистра сведений нет типизированной ссылки-результата:
	// она адресуется полным ключом, а результат связывается хешем.
	ТребуетсяСсылка = OperationKind <> "constant.set"
		И Не AIR_WriteCore.ЭтоОперацияРегистра(OperationKind)
		И Не AIR_WriteCore.ЭтоОперацияНабораБухгалтерии(OperationKind);
	Возврат AcceptedAt <> Дата(1, 1, 1)
		И Outcome = "applied"
		И ErrorCode = ""
		И TerminalHTTPStatus = 200
		И Result <> ""
		И ResultValueHash <> ""
		И ?(ТребуетсяСсылка, ResultReference <> "", ResultReference = "");

КонецФункции

Функция НеуспехКорректен()

	Если AcceptedAt = Дата(1, 1, 1) ИЛИ Outcome <> "failed" Тогда
		Возврат Ложь;
	КонецЕсли;
	Если ErrorCode = "conflict" Тогда
		Возврат TerminalHTTPStatus = 409;
	КонецЕсли;
	Если ErrorCode = "apply_failed" Тогда
		Возврат TerminalHTTPStatus = 500;
	КонецЕсли;
	// Сохранённый opt-in-план создания элемента и план записи регистра
	// допускают подтверждённый rollback с именованным отказом прав/допуска.
	// Прежние планы и остальные виды операций этот код не получают.
	Если (ErrorCode = "user_not_admitted" ИЛИ ErrorCode = "operation_not_allowed")
		И TerminalHTTPStatus = 403 Тогда
		Если AIR_WriteCore.ЭтоСтрокаПланаСчетов(Plan)
			И (OperationKind = "object.create"
				ИЛИ OperationKind = "object.update"
				ИЛИ OperationKind = "object.mark_deleted"
				ИЛИ OperationKind = "object.delete")
			И DescriptorVersion = 1 Тогда
			// account-v1: именованный отказ прав/допуска сохраняется и не
			// подменяется общим 500.
			Возврат Истина;
		КонецЕсли;
		Если OperationKind = "object.create"
			И DescriptorVersion = 1
			И AIR_WriteCore.ЭтоСтрокаПланаСозданияПоМетаданным(Plan) Тогда
			Возврат Истина;
		КонецЕсли;
		Если AIR_WriteCore.ЭтоОперацияРегистра(OperationKind)
			И DescriptorVersion = 1
			И AIR_WriteCore.ЭтоСтрокаПланаРегистра(Plan) Тогда
			Возврат Истина;
		КонецЕсли;
		Если AIR_WriteCore.СтрокиСовпадаютТочно(OperationKind, "catalog.element.edit")
			И DescriptorVersion = 1
			И AIR_WriteCore.ЭтоСтрокаПланаДокумента(Plan, Истина) Тогда
			Возврат Истина;
		КонецЕсли;
		Если AIR_WriteCore.ЭтоОперацияДокумента(OperationKind)
			И DescriptorVersion = 1
			И AIR_WriteCore.ЭтоСтрокаПланаДокумента(Plan) Тогда
			// document-v1: подтверждённый rollback с именованным отказом
			// прав/допуска не подменяется общим apply_failed 500.
			Возврат Истина;
		КонецЕсли;
		Если AIR_WriteCore.СтрокиСовпадаютТочно(OperationKind, "document.post")
			И DescriptorVersion = 1
			И AIR_WriteCore.ЭтоСтрокаПланаПроведенияДокумента(Plan) Тогда
			Возврат Истина;
		КонецЕсли;
		Если AIR_WriteCore.ЭтоОперацияПВХ(OperationKind)
			И DescriptorVersion = 1
			И AIR_WriteCore.ЭтоСтрокаПланаПВХ(Plan) Тогда
			// characteristic-type-v1: именованный отказ прав/допуска
			// сохраняется и не подменяется общим 500.
			Возврат Истина;
		КонецЕсли;
		Если (OperationKind = "object.create"
				ИЛИ OperationKind = "object.update"
				ИЛИ OperationKind = "object.mark_deleted"
				ИЛИ OperationKind = "object.delete")
			И DescriptorVersion = 1
			И AIR_WriteCore.ЭтоСтрокаПланаВидовРасчета(Plan) Тогда
			// calculation-type-v1: именованный отказ прав/допуска
			// сохраняется и не подменяется общим 500.
			Возврат Истина;
		КонецЕсли;
		Если (OperationKind = "object.create"
				ИЛИ OperationKind = "object.update"
				ИЛИ OperationKind = "object.mark_deleted"
				ИЛИ OperationKind = "object.delete")
			И DescriptorVersion = 1
			И AIR_WriteCore.ЭтоСтрокаПланаУзловОбмена(Plan) Тогда
			// exchange-node-v1: именованный отказ прав/допуска
			// сохраняется и не подменяется общим 500.
			Возврат Истина;
		КонецЕсли;
		Если (OperationKind = "object.create"
				ИЛИ OperationKind = "object.update"
				ИЛИ OperationKind = "object.mark_deleted"
				ИЛИ OperationKind = "object.delete")
			И DescriptorVersion = 1
			И AIR_WriteCore.ЭтоСтрокаПланаWorkflow(Plan) Тогда
			// workflow-object-v1: именованный отказ прав/допуска
			// сохраняется и не подменяется общим 500.
			Возврат Истина;
		КонецЕсли;
		Если AIR_WriteCore.ЭтоОперацияНабораБухгалтерии(OperationKind)
			И DescriptorVersion = 1
			И AIR_WriteCore.ЭтоСтрокаПланаБухгалтерии(Plan) Тогда
			// accounting-register-set-v1: подтверждённый rollback с
			// именованным отказом прав/допуска не подменяется общим 500.
			Возврат Истина;
		КонецЕсли;
	КонецЕсли;

	Возврат Ложь;

КонецФункции

Функция НеизвестностьКорректна()

	Возврат AcceptedAt <> Дата(1, 1, 1)
		И Outcome = "unknown"
		И ErrorCode = "outcome_unknown"
		И TerminalHTTPStatus = 500
		И Result = ""
		И ResultValueHash = ""
		И ResultReference = "";

КонецФункции
