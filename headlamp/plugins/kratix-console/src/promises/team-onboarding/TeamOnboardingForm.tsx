import { Box, Typography } from '@mui/material';
import BooleanField from '../../kratix/form/BooleanField';
import Field from '../../kratix/form/Field';
import MultiSelectField from '../../kratix/form/MultiSelectField';
import SelectField from '../../kratix/form/SelectField';
import type { FormModule, FormProps, FormValues } from '../../kratix/form/types';
import { collectErrors, name, oneOf, required, text } from '../../kratix/form/validators';
import { personRef, usePeople } from '../../kratix/usePeople';
import { platformConfig } from '../../platform.config';
import { ExistingGroupField } from '../GroupChoiceFields';
import { EXISTING_GROUP_PATTERN } from '../resourceGroupChoice';
import { groupsForEnvironment, useResourceGroups } from '../useResourceGroups';

// The TeamOnboardingRequest spec in promises/team-onboarding/promise.yaml, with
// the checks of the Backstage onboarding wizard
// (backstage/templates/onboarding-wizard.yaml). `spec.businessUnit` is not a
// field here: it is the business unit chosen on the request page, so the spec
// and the business unit label always agree.
const ENVIRONMENTS = [
  { value: 'dev', label: 'Development' },
  { value: 'tst', label: 'Test' },
  { value: 'acc', label: 'Acceptance' },
  { value: 'prd', label: 'Production' },
];
const LOCATIONS = [
  { value: 'westeurope', label: 'West Europe' },
  { value: 'northeurope', label: 'North Europe' },
];

const PEOPLE_FALLBACK_NOTE =
  'The list of people could not be loaded, so type the catalog entity ref instead.';

function TeamOnboardingForm({ values, errors, onChange }: FormProps) {
  // The people of platform-model/organization/people/ (ConfigMap platform-people).
  // A dropdown sends the same value as Backstage's person picker: user:default/<name>.
  // Without the list the fields stay text fields, so a request can still be made.
  const { people, loading, error: peopleError } = usePeople(platformConfig);
  const personOptions = people.map(person => ({
    value: personRef(person),
    label: person.displayName,
  }));
  const hasPeople = personOptions.length > 0;
  // The existing resource groups (ResourceGroupRequests) of the chosen environment.
  const resourceGroups = useResourceGroups(platformConfig.requestNamespace);
  const noGroups =
    !resourceGroups.loading &&
    !resourceGroups.error &&
    groupsForEnvironment(resourceGroups.groups, text(values.environment)).length === 0;
  const groupModes = [
    { value: 'none', label: 'None' },
    { value: 'new', label: 'Create a new resource group' },
  ];
  if (!noGroups || text(values.resourceGroupMode) === 'existing') {
    groupModes.push({ value: 'existing', label: 'Use an existing resource group' });
  }
  const fallbackNote = !loading && !hasPeople && peopleError ? ` ${PEOPLE_FALLBACK_NOTE}` : '';
  return (
    <Box display="flex" flexDirection="column" gap={2}>
      <Field
        name="appName"
        label="Team name"
        value={text(values.appName)}
        onChange={onChange}
        error={errors.appName}
        helperText="Unique team identifier, lowercase and hyphenated, for example commerce-payments."
        required
      />
      <Field
        name="displayName"
        label="Display name"
        value={text(values.displayName)}
        onChange={onChange}
        error={errors.displayName}
        helperText='Human-readable name, for example "Commerce Payments".'
        required
      />
      <Field
        name="description"
        label="Description"
        value={text(values.description)}
        onChange={onChange}
        helperText="What does your team own or build?"
        multiline
      />
      {hasPeople ? (
        <SelectField
          name="productOwner"
          label="Product owner"
          value={text(values.productOwner)}
          options={personOptions}
          onChange={onChange}
          error={errors.productOwner}
          placeholder="Choose a person"
          required
        />
      ) : (
        <Field
          name="productOwner"
          label="Product owner"
          value={text(values.productOwner)}
          onChange={onChange}
          error={errors.productOwner}
          helperText={`Catalog entity ref, for example user:default/jane-doe.${fallbackNote}`}
          required
        />
      )}
      {hasPeople ? (
        <SelectField
          name="engineeringManager"
          label="Engineering manager"
          value={text(values.engineeringManager)}
          options={[{ value: '', label: 'None' }, ...personOptions]}
          onChange={onChange}
        />
      ) : (
        <Field
          name="engineeringManager"
          label="Engineering manager"
          value={text(values.engineeringManager)}
          onChange={onChange}
          helperText={`Catalog entity ref.${fallbackNote}`}
        />
      )}
      {hasPeople ? (
        <MultiSelectField
          name="teamMembers"
          label="Team members"
          value={list(values.teamMembers)}
          options={personOptions}
          onChange={(fieldName, chosen) => onChange(fieldName, chosen.join(','))}
          helperText="Hold Ctrl or Cmd to choose more than one."
        />
      ) : (
        <Field
          name="teamMembers"
          label="Team members"
          value={text(values.teamMembers)}
          onChange={onChange}
          helperText={`Catalog entity refs, separated by commas.${fallbackNote}`}
        />
      )}
      <SelectField
        name="environment"
        label="Environment"
        value={text(values.environment)}
        options={ENVIRONMENTS}
        onChange={onChange}
        error={errors.environment}
        required
      />
      <SelectField
        name="location"
        label="Azure region"
        value={text(values.location)}
        options={LOCATIONS}
        onChange={onChange}
        error={errors.location}
        required
      />
      <Typography variant="subtitle2">Resources</Typography>
      <Typography variant="body2">
        Kubernetes namespace {text(values.appName) || '<team>'}-
        {text(values.environment) || '<env>'} is always created.
      </Typography>
      <SelectField
        name="resourceGroupMode"
        label="Azure resource group"
        value={text(values.resourceGroupMode) || 'none'}
        options={groupModes}
        onChange={onChange}
        error={errors.resourceGroupMode}
        helperText="A Key Vault and a Storage Account share one resource group. Needed if you choose either."
      />
      {text(values.resourceGroupMode) === 'new' && (
        <Typography variant="body2">
          Created as teknologi-eur1-{text(values.environment) || '<env>'}-
          {text(values.appName) || '<team>'}-rg.
        </Typography>
      )}
      {text(values.resourceGroupMode) === 'existing' && (
        <ExistingGroupField
          name="existingResourceGroup"
          value={text(values.existingResourceGroup)}
          environment={text(values.environment)}
          groups={resourceGroups}
          onChange={onChange}
          error={errors.existingResourceGroup}
        />
      )}
      <BooleanField
        name="keyvault"
        label="Azure Key Vault"
        value={values.keyvault === true}
        onChange={onChange}
        helperText="For credentials, API keys and certificates."
      />
      <BooleanField
        name="storageAccount"
        label="Azure Storage Account"
        value={values.storageAccount === true}
        onChange={onChange}
        helperText="Blob and file storage."
      />
    </Box>
  );
}

/** Splits a comma-separated list, dropping empty entries. */
function list(value: unknown): string[] {
  return text(value)
    .split(',')
    .map(item => item.trim())
    .filter(item => item !== '');
}

/** A Key Vault or Storage Account needs a group; an existing one needs a valid name. */
function groupErrors(values: FormValues): Record<string, string | undefined> {
  const mode = text(values.resourceGroupMode);
  if ((values.keyvault === true || values.storageAccount === true) && mode === 'none') {
    return {
      resourceGroupMode:
        'A Key Vault or Storage Account needs a resource group: create a new one or use an existing one',
    };
  }
  if (mode === 'existing' && !EXISTING_GROUP_PATTERN.test(text(values.existingResourceGroup))) {
    return { existingResourceGroup: 'Use the full name, like teknologi-eur1-dev-platform-rg' };
  }
  return {};
}

export const teamOnboardingForm: FormModule = {
  kind: 'TeamOnboardingRequest',
  title: 'Team onboarding',
  description: 'Register a team and its resources; a platform engineer approves the pull request',
  initialValues: {
    appName: '',
    displayName: '',
    description: '',
    productOwner: '',
    engineeringManager: '',
    teamMembers: '',
    environment: 'dev',
    location: 'westeurope',
    resourceGroupMode: 'none',
    existingResourceGroup: '',
    keyvault: false,
    storageAccount: false,
  },
  Form: TeamOnboardingForm,
  validate: (values: FormValues) =>
    collectErrors({
      appName: name(values.appName, 'Team name', {
        pattern: /^[a-z0-9-]+$/,
        patternMessage: 'Team name may contain only lowercase letters, digits and hyphens',
      }),
      displayName: required(values.displayName, 'Display name'),
      productOwner: required(values.productOwner, 'Product owner'),
      environment: oneOf(
        values.environment,
        'Environment',
        ENVIRONMENTS.map(e => e.value)
      ),
      location: oneOf(
        values.location,
        'Azure region',
        LOCATIONS.map(l => l.value)
      ),
      resourceGroupMode: oneOf(values.resourceGroupMode, 'Resource group', [
        'none',
        'new',
        'existing',
      ]),
      ...groupErrors(values),
    }),
  // As the Backstage onboarding wizard names it: <team name>-<environment>-onboarding.
  requestName: values => `${text(values.appName)}-${text(values.environment)}-onboarding`,
  toSpec: (values, { businessUnit }) => ({
    appName: text(values.appName),
    displayName: text(values.displayName),
    businessUnit,
    description: text(values.description),
    productOwner: text(values.productOwner),
    engineeringManager: text(values.engineeringManager),
    teamMembers: list(values.teamMembers),
    environment: text(values.environment),
    location: text(values.location),
    resources: {
      namespace: true,
      resourceGroup: text(values.resourceGroupMode) === 'new',
      existingResourceGroup:
        text(values.resourceGroupMode) === 'existing' ? text(values.existingResourceGroup) : '',
      keyvault: values.keyvault === true,
      storageAccount: values.storageAccount === true,
    },
  }),
};
