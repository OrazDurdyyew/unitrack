import { useI18n } from 'vue-i18n';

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

  return {
    localizeUserName,
    localizeReason,
    localizeReportType,
    localizeFaculty,
    localizeAction,
    localizeRemovalReason,
  };
}
