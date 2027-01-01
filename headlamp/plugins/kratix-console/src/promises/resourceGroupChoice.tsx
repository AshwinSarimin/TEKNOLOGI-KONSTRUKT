import type { FormErrors, FormValues } from '../kratix/form/types';
import { name, text } from '../kratix/form/validators';

// How a request picks the Azure resource group it lives in: a new one (the
// Promise creates it) or an existing one. The names follow
// promises/resource-group/promise.yaml: teknologi-eur1-<environment>-<name>-rg.

export const NEW_GROUP_PATTERN = /^[a-z][a-z0-9]*(-[a-z0-9]+)*$/;
export const EXISTING_GROUP_PATTERN =
  /^teknologi-eur1-(dev|tst|acc|prd)-[a-z][a-z0-9]*(-[a-z0-9]+)*-rg$/;

export type GroupMode = 'new' | 'existing';

export const groupModeOf = (values: FormValues): GroupMode =>
  text(values.resourceGroupMode) === 'existing' ? 'existing' : 'new';

export const newGroupFullName = (environment: string, groupName: string) =>
  `teknologi-eur1-${environment}-${groupName}-rg`;

/** Field errors of the choice; empty when the choice is valid. */
export function validateGroupChoice(values: FormValues): FormErrors {
  const errors: FormErrors = {};
  if (groupModeOf(values) === 'new') {
    const message = name(values.resourceGroupName, 'Resource group name', {
      pattern: NEW_GROUP_PATTERN,
      patternMessage:
        'Resource group name must be lowercase letters, digits and single hyphens, starting with a letter',
      maxLength: 40,
    });
    if (message) {
      errors.resourceGroupName = message;
    }
  } else {
    const message = name(values.existingResourceGroup, 'Existing resource group', {
      pattern: EXISTING_GROUP_PATTERN,
      patternMessage: 'Use the full name, like teknologi-eur1-dev-platform-rg',
    });
    if (message) {
      errors.existingResourceGroup = message;
    }
  }
  return errors;
}

/** The spec fields of a Key Vault or Storage Account request for the choice. */
export function groupChoiceSpec(values: FormValues, environment: string) {
  if (groupModeOf(values) === 'existing') {
    return { resourceGroupName: text(values.existingResourceGroup), createResourceGroup: false };
  }
  return {
    resourceGroupName: newGroupFullName(environment, text(values.resourceGroupName)),
    createResourceGroup: true,
  };
}

export const GROUP_CHOICE_INITIAL = {
  resourceGroupMode: 'new',
  resourceGroupName: '',
  existingResourceGroup: '',
};
