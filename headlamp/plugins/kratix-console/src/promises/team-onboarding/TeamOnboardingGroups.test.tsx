import '@testing-library/jest-dom';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { FormValues } from '../../kratix/form/types';
import { teamOnboardingForm } from './TeamOnboardingForm';

const request = vi.fn();
vi.mock('@kinvolk/headlamp-plugin/lib/ApiProxy', () => ({
  request: (...args: unknown[]) => request(...args),
}));

const { Form } = teamOnboardingForm;

/** Answers the resource group list; the people list is not what these tests are about. */
function answer(groups: { name: string; environment: string }[]) {
  request.mockImplementation((path: string) =>
    path.endsWith('/resourcegrouprequests')
      ? Promise.resolve({ items: groups.map(spec => ({ metadata: { name: spec.name }, spec })) })
      : Promise.reject(new Error('not needed here'))
  );
}

function Harness({ initial }: { initial: FormValues }) {
  const [values, setValues] = useState<FormValues>({
    ...teamOnboardingForm.initialValues,
    ...initial,
  });
  return (
    <Form
      values={values}
      errors={{}}
      onChange={(name, value) => setValues(current => ({ ...current, [name]: value }))}
    />
  );
}

const modeOptions = () =>
  within(screen.getByLabelText(/Azure resource group/))
    .getAllByRole('option')
    .map(option => (option as HTMLOptionElement).value);

describe('Team onboarding: existing resource group', () => {
  beforeEach(() => {
    request.mockReset();
  });

  it('offers the groups of the environment and sends the full Azure name', async () => {
    answer([
      { name: 'platform', environment: 'dev' },
      { name: 'shop', environment: 'tst' },
    ]);
    render(<Harness initial={{ resourceGroupMode: 'existing' }} />);

    await waitFor(() =>
      expect(screen.getByLabelText(/Existing resource group/).tagName).toBe('SELECT')
    );
    const field = screen.getByLabelText(/Existing resource group/);
    const options = within(field)
      .getAllByRole('option')
      .map(o => (o as HTMLOptionElement).value);
    expect(options).toEqual(['', 'teknologi-eur1-dev-platform-rg']);
    await userEvent.selectOptions(field, 'teknologi-eur1-dev-platform-rg');
    expect((field as HTMLSelectElement).value).toBe('teknologi-eur1-dev-platform-rg');
  });

  it('offers "existing" only when a group exists for the environment', async () => {
    answer([{ name: 'shop', environment: 'tst' }]);
    render(<Harness initial={{}} />);
    await waitFor(() => expect(modeOptions()).toEqual(['none', 'new']));
  });

  it('offers "existing" when there is a group for the environment', async () => {
    answer([{ name: 'platform', environment: 'dev' }]);
    render(<Harness initial={{}} />);
    await waitFor(() => expect(request).toHaveBeenCalled());
    await waitFor(() => expect(modeOptions()).toEqual(['none', 'new', 'existing']));
  });
});
