import { useI18n } from 'vue-i18n';

const EXACT_IMPORT_MESSAGES: Record<string, string> = {
  'отсутствует обязательный столбец': 'errors.importMessages.missingColumn',
  'ФИО обязательно': 'errors.importMessages.fullNameRequired',
  'укажите учебную группу при импорте или выберите её перед загрузкой':
    'errors.importMessages.groupOrColumnRequired',
  'номер студенческого обязателен': 'errors.importMessages.studentCardRequired',
  'название группы обязательно': 'errors.importMessages.groupNameRequired',
  'код факультета обязателен': 'errors.importMessages.facultyCodeRequired',
  'некорректный год набора': 'errors.importMessages.invalidAdmissionYear',
  'логин не короче 3 символов': 'errors.importMessages.usernameTooShort',
  'пароль не короче 10 символов': 'errors.importMessages.passwordTooShort',
  'найдено несколько студентов с таким ФИО — укажите группу или номер студенческого':
    'errors.importMessages.multipleStudentsFound',
  'студент не найден в базе; укажите группу для создания нового':
    'errors.importMessages.studentNotFoundNeedGroup',
  'недостаточно прав для назначения куратора': 'errors.importMessages.curatorNoPermission',
  'для этой роли требуется код факультета': 'errors.importMessages.roleRequiresFaculty',
  'для руководящих и админ-ролей faculty_code должен быть пустым':
    'errors.importMessages.roleForbidsFaculty',
};

const PREFIXED_IMPORT_MESSAGES: [string, string][] = [
  ['неизвестная роль: ', 'errors.importMessages.unknownRole'],
  ['общежитие не найдено: ', 'errors.importMessages.dormitoryNotFound'],
  ['группа не найдена: ', 'errors.importMessages.groupNotFound'],
  ['факультет не найден или недоступен: ', 'errors.importMessages.facultyNotFoundOrForbidden'],
  ['факультет не найден: ', 'errors.importMessages.facultyNotFound'],
  ['куратор не найден среди активных сотрудников: ', 'errors.importMessages.curatorNotFound'],
  [
    'куратором можно назначить только преподавателя: ',
    'errors.importMessages.curatorMustBeTeacher',
  ],
  ['куратор относится к другому факультету: ', 'errors.importMessages.curatorOtherFaculty'],
  ['недостаточно прав для роли: ', 'errors.importMessages.roleNoPermission'],
];

const SERVER_VALIDATION_PATTERNS: [string, string][] = [
  ['внеплановые отчёты отключены', 'errors.server.adhocDisabled'],
  ['не проводится в этот день недели', 'errors.server.wrongWeekday'],
  ['обязательно название', 'errors.server.titleRequired'],
  ['не относится к факультету группы', 'errors.server.reportTypeWrongFaculty'],
  ['Недопустимая дата отчёта', 'errors.server.invalidDate'],
  ['требуется причина', 'errors.server.reasonRequired'],
  ['причина отсутствия не найдена', 'errors.server.reasonNotFound'],
  ['обязателен комментарий', 'errors.server.commentRequired'],
  ['список строк пуст', 'errors.server.emptyItems'],
  ['недопустимое состояние строки', 'errors.server.invalidItemState'],
  ['Ошибка валидации', 'errors.server.validationError'],
];

export function useLocalizer() {
  const i18n = useI18n();

  function localizeUserName(name?: string | null, username?: string | null): string {
    if (username && i18n.te(`entities.userByUsername.${username}`)) {
      return i18n.t(`entities.userByUsername.${username}`);
    }
    if (name && i18n.te(`entities.users.${name}`)) {
      return i18n.t(`entities.users.${name}`);
    }
    return name ?? '';
  }

  function localizeReason(codeOrName?: string | null): string {
    if (!codeOrName) return '';
    if (i18n.te(`entities.reasons.${codeOrName}`)) {
      return i18n.t(`entities.reasons.${codeOrName}`);
    }
    return codeOrName;
  }

  function localizeReportType(codeOrName?: string | null): string {
    if (!codeOrName) return '';
    if (i18n.te(`entities.reportTypes.${codeOrName}`)) {
      return i18n.t(`entities.reportTypes.${codeOrName}`);
    }
    return codeOrName;
  }

  function localizeFaculty(codeOrName?: string | null): string {
    if (!codeOrName) return '';
    if (i18n.te(`entities.faculties.${codeOrName}`)) {
      return i18n.t(`entities.faculties.${codeOrName}`);
    }
    return codeOrName;
  }

  function localizeAction(action?: string | null): string {
    if (!action) return '';
    if (i18n.te(`entities.actions.${action}`)) {
      return i18n.t(`entities.actions.${action}`);
    }
    return action;
  }

  function localizeRemovalReason(name?: string | null): string {
    if (!name) return '';
    if (i18n.te(`entities.removalReasons.${name}`)) {
      return i18n.t(`entities.removalReasons.${name}`);
    }
    return name;
  }

  function localizeImportField(field?: string | null): string {
    if (!field) return '';
    if (i18n.te(`errors.importFields.${field}`)) {
      return i18n.t(`errors.importFields.${field}`);
    }
    return field;
  }

  function translateImportCore(core: string): string {
    const exactKey = EXACT_IMPORT_MESSAGES[core];
    if (exactKey) return i18n.t(exactKey);

    for (const [prefix, key] of PREFIXED_IMPORT_MESSAGES) {
      if (core.startsWith(prefix)) {
        return i18n.t(key, { value: core.slice(prefix.length) });
      }
    }

    if (core.includes('не найден word/document.xml'))
      return i18n.t('errors.importMessages.emptyDocx');
    if (core.includes('некорректный файл docx') || core.includes('word/document.xml')) {
      return i18n.t('errors.importMessages.invalidDocx');
    }
    if (core.includes('не найден лист данных')) return i18n.t('errors.importMessages.emptyXlsx');
    if (core.includes('файл xlsx') || core.includes('sharedStrings.xml')) {
      return i18n.t('errors.importMessages.invalidXlsx');
    }
    if (core.includes('чтение CSV') || core.includes('чтение строки CSV')) {
      return i18n.t('errors.importMessages.invalidCsv');
    }
    return core;
  }

  function localizeImportError(message?: string | null): string {
    if (!message) return '';
    const match = /^(\[[^\]]+\]\s*)(.*)$/.exec(message);
    if (match) {
      const filePrefix = match[1] ?? '';
      const rest = (match[2] ?? '').trim();
      return `${filePrefix}${translateImportCore(rest)}`;
    }
    return translateImportCore(message.trim());
  }

  function localizeServerError(raw?: string | null): string {
    if (!raw) return '';
    const cleaned = raw.replace(/^ошибка валидации:\s*/i, '').trim();
    for (const [needle, key] of SERVER_VALIDATION_PATTERNS) {
      if (cleaned.includes(needle)) {
        return i18n.t(key);
      }
    }
    return cleaned;
  }

  function localizeNotificationTitle(eventType: string, rawTitle?: string | null): string {
    if (eventType === 'change_request_resolved' && rawTitle) {
      if (rawTitle.includes('утверждён')) {
        return i18n.t('pages.notifications.events.change_request_approved');
      }
      if (rawTitle.includes('отклонён')) {
        return i18n.t('pages.notifications.events.change_request_rejected');
      }
    }
    const key = `pages.notifications.events.${eventType}`;
    return i18n.te(key) ? i18n.t(key) : (rawTitle ?? '');
  }

  function localizeNotificationBody(body?: string | null): string {
    if (!body) return '';
    if (body === 'Изменения применены к отчёту') {
      return i18n.t('pages.notifications.bodies.changesApplied');
    }
    const remMatch = /^Запрос ожидает рассмотрения более (\d+) дн/i.exec(body);
    if (remMatch?.[1]) {
      return i18n.t('pages.notifications.bodies.reminderDays', { days: remMatch[1] });
    }
    const dashIdx = body.indexOf(' — ');
    if (dashIdx > 0) {
      const groupPart = body.slice(0, dashIdx);
      const reportTypePart = body.slice(dashIdx + 3);
      return `${groupPart} — ${localizeReportType(reportTypePart)}`;
    }
    return body;
  }

  return {
    localizeUserName,
    localizeReason,
    localizeReportType,
    localizeFaculty,
    localizeAction,
    localizeRemovalReason,
    localizeImportField,
    localizeImportError,
    localizeServerError,
    localizeNotificationTitle,
    localizeNotificationBody,
  };
}
