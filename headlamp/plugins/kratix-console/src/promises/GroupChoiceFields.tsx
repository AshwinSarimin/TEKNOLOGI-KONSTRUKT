import { useEffect } from 'react';
import Field from '../kratix/form/Field';
import SelectField from '../kratix/form/SelectField';
import type { FormErrors, FormValues } from '../kratix/form/types';
import { text } from '../kratix/form/validators';
import { platformConfig } from '../platform.config';
import { groupModeOf, newGroupFullName } from './resourceGroupChoice';
import {
  groupsForEnvironment,
  type ResourceGroupsResult,
  useResourceGroups,
} from './useResourceGroups';

const LIST_FALLBACK_NOTE =
  'The list of resource groups could not be loaded, so type the full name instead.';

export interface ExistingGroupFieldProps {
  /** The form field that holds the chosen group's full Azure name. */
  name: string;
  value: string;
  /** The request's environment: only the groups of that environment are offered. */
  environment: string;
  /** The existing groups, from `useResourceGroups`, read once by the form. */
  groups: ResourceGroupsResult;
  onChange: (name: string, value: unknown) => void;
  error?: string;
}

/**
 * The existing resource group: a dropdown over the groups that exist for the
 * environment (the ResourceGroupRequests on the hub). The value is the full
 * Azure name, as it was when it was typed. If the list cannot be read the
 * field is a text field, so a request can still be made.
 */
export function ExistingGroupField({
  name,
  value,
  environment,
  groups: { groups, loading, error: listError },
  onChange,
  error,
}: ExistingGroupFieldProps) {
  const names = groupsForEnvironment(groups, environment).map(group => group.name);
  const list = !loading && !listError;
  // A group chosen for another environment is no longer an option: clear it, so the
  // form never holds a value the dropdown does not show.
  const stale = list && value !== '' && !names.includes(value);
  useEffect(() => {
    if (stale) {
      onChange(name, '');
    }
  }, [stale, name, onChange]);

  if (list && names.length > 0) {
    return (
      <SelectField
        name={name}
        label="Existing resource group"
        value={stale ? '' : value}
        options={names.map(full => ({ value: full }))}
        onChange={onChange}
        error={error}
        placeholder="Choose a resource group"
        required
      />
    );
  }
  if (list) {
    return (
      <Field
        name={name}
        label="Existing resource group"
        value={value}
        onChange={onChange}
        error={error}
        helperText={`No resource group exists for ${
          environment || 'this environment'
        } yet. Create a new one instead.`}
        required
      />
    );
  }
  return (
    <Field
      name={name}
      label="Existing resource group"
      value={value}
      onChange={onChange}
      error={error}
      helperText={`Full name, for example teknologi-eur1-dev-platform-rg.${
        listError ? ` ${LIST_FALLBACK_NOTE}` : ''
      }`}
      required
    />
  );
}

interface GroupChoiceFieldsProps {
  values: FormValues;
  errors: FormErrors;
  onChange: (name: string, value: unknown) => void;
}

/** The mode select and the field that goes with it. */
export function GroupChoiceFields({ values, errors, onChange }: GroupChoiceFieldsProps) {
  const mode = groupModeOf(values);
  const environment = text(values.environment);
  const resourceGroups = useResourceGroups(platformConfig.requestNamespace);
  const { groups, loading, error: listError } = resourceGroups;
  // With no group to pick from, offer only a new one (unless "existing" is already chosen).
  const noGroups = !loading && !listError && groupsForEnvironment(groups, environment).length === 0;
  const options = [{ value: 'new', label: 'Create a new resource group' }];
  if (!noGroups || mode === 'existing') {
    options.push({ value: 'existing', label: 'Use an existing resource group' });
  }
  return (
    <>
      <SelectField
        name="resourceGroupMode"
        label="Resource group"
        value={mode}
        options={options}
        onChange={onChange}
        required
      />
      {mode === 'new' ? (
        <Field
          name="resourceGroupName"
          label="New resource group name"
          value={text(values.resourceGroupName)}
          onChange={onChange}
          error={errors.resourceGroupName}
          helperText={`Created as ${newGroupFullName(
            environment || '<environment>',
            text(values.resourceGroupName) || '<name>'
          )}.`}
          required
        />
      ) : (
        <ExistingGroupField
          name="existingResourceGroup"
          value={text(values.existingResourceGroup)}
          environment={environment}
          groups={resourceGroups}
          onChange={onChange}
          error={errors.existingResourceGroup}
        />
      )}
    </>
  );
}
