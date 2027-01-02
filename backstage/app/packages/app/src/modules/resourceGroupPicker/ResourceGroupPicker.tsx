import { useEffect, useState } from 'react';
import {
  discoveryApiRef,
  fetchApiRef,
  useApi,
} from '@backstage/frontend-plugin-api';
import type { FieldExtensionComponentProps } from '@backstage/plugin-scaffolder-react';
import { TextField } from '@material-ui/core';

interface ResourceGroup {
  /** The full Azure name, teknologi-eur1-<environment>-<name>-rg. */
  name: string;
  environment: string;
  businessUnit: string;
}

type Load =
  | { state: 'loading' }
  | { state: 'error' }
  | { state: 'ready'; groups: ResourceGroup[] };

const ENVIRONMENTS = ['dev', 'tst', 'acc', 'prd'];

/**
 * An existing Azure resource group, picked from the groups that exist (the
 * backend plugin resource-groups, which lists the ResourceGroupRequests of the
 * signed-in user's business units). The value is the full Azure name, as it was
 * when it was typed. The environment comes from the form's `environment` field;
 * where that is asked on a later page (the onboarding wizard) every environment
 * is listed. If the list cannot be read, the field is a text field.
 */
export const ResourceGroupPicker = ({
  formData,
  onChange,
  rawErrors,
  required,
  schema,
  formContext,
  idSchema,
}: FieldExtensionComponentProps<string>) => {
  const discoveryApi = useApi(discoveryApiRef);
  const fetchApi = useApi(fetchApiRef);
  const formValues = (formContext?.formData ?? {}) as Record<string, unknown>;
  const environment =
    typeof formValues.environment === 'string' &&
    ENVIRONMENTS.includes(formValues.environment)
      ? formValues.environment
      : undefined;
  const [load, setLoad] = useState<Load>({ state: 'loading' });

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const baseUrl = await discoveryApi.getBaseUrl('resource-groups');
        const query = environment ? `?environment=${environment}` : '';
        const response = await fetchApi.fetch(`${baseUrl}/groups${query}`);
        if (!response.ok) {
          throw new Error(`status ${response.status}`);
        }
        const groups = (await response.json()) as ResourceGroup[];
        if (!cancelled) {
          setLoad({ state: 'ready', groups });
        }
      } catch {
        if (!cancelled) {
          setLoad({ state: 'error' });
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [discoveryApi, fetchApi, environment]);

  const names =
    load.state === 'ready' ? load.groups.map(group => group.name) : [];
  const value = formData ?? '';
  // A group chosen for another environment is no longer an option: clear it,
  // so the form never holds a value the select does not show.
  const stale =
    load.state === 'ready' &&
    names.length > 0 &&
    value !== '' &&
    !names.includes(value);
  useEffect(() => {
    if (stale) {
      onChange(undefined);
    }
  }, [stale, onChange]);

  const common = {
    id: idSchema?.$id ?? 'resource-group-picker',
    label: schema?.title ?? 'Existing resource group',
    required,
    error: !!rawErrors?.length,
    fullWidth: true,
    margin: 'normal' as const,
  };

  if (load.state === 'ready' && names.length > 0) {
    return (
      <TextField
        {...common}
        select
        value={stale ? '' : value}
        onChange={event => onChange(event.target.value || undefined)}
        helperText={schema?.description}
        SelectProps={{ native: true }}
        InputLabelProps={{ shrink: true }}
      >
        <option value="">Choose a resource group</option>
        {names.map(name => (
          <option key={name} value={name}>
            {name}
          </option>
        ))}
      </TextField>
    );
  }

  let note: string | undefined;
  if (load.state === 'ready') {
    note = `No resource group exists${
      environment ? ` for ${environment}` : ''
    } yet. Create a new one instead.`;
  } else if (load.state === 'error') {
    note =
      'The list of resource groups could not be loaded, so type the full name instead.';
  }
  return (
    <TextField
      {...common}
      value={value}
      onChange={event => onChange(event.target.value || undefined)}
      helperText={[schema?.description, note].filter(Boolean).join(' ')}
    />
  );
};
