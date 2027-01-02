import '@testing-library/jest-dom';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { PeopleResult } from '../../kratix/usePeople';
import { teamOnboardingForm } from './TeamOnboardingForm';

const people = [
  { name: 'ashwin-sarimin', displayName: 'Ashwin Sarimin', businessUnit: 'platform' },
  { name: 'vjera-rundberg', displayName: 'Vjera Rundberg', businessUnit: 'product' },
];

// The resource group list is not what these tests are about: it never arrives.
vi.mock('@kinvolk/headlamp-plugin/lib/ApiProxy', () => ({
  request: () => new Promise(() => {}),
}));

let result: PeopleResult;
// The real hook needs Headlamp's ApiProxy, which tests cannot load. personRef is
// the same one-liner as in usePeople.ts; usePeople.test.ts covers the real one.
vi.mock('../../kratix/usePeople', () => ({
  usePeople: () => result,
  personRef: (person: { name: string }) => `user:default/${person.name}`,
}));

const { Form } = teamOnboardingForm;

/** Keeps the values like the request page does, so a controlled field sees its own changes. */
function Harness({ onChange }: { onChange: (name: string, value: unknown) => void }) {
  const [values, setValues] = useState(teamOnboardingForm.initialValues);
  return (
    <Form
      values={values}
      errors={{}}
      onChange={(name, value) => {
        setValues(current => ({ ...current, [name]: value }));
        onChange(name, value);
      }}
    />
  );
}

describe('Team onboarding people fields', () => {
  beforeEach(() => {
    result = { people, loading: false, error: false };
  });

  it('offers the people as dropdowns, with the Backstage entity ref as the value', async () => {
    const onChange = vi.fn();
    render(<Form values={teamOnboardingForm.initialValues} errors={{}} onChange={onChange} />);

    const owner = screen.getByLabelText(/Product owner/);
    expect(owner.tagName).toBe('SELECT');
    expect(within(owner).getByRole('option', { name: 'Vjera Rundberg' })).toHaveValue(
      'user:default/vjera-rundberg'
    );
    await userEvent.selectOptions(owner, 'user:default/vjera-rundberg');
    expect(onChange).toHaveBeenCalledWith('productOwner', 'user:default/vjera-rundberg');

    const manager = screen.getByLabelText('Engineering manager');
    expect(manager.tagName).toBe('SELECT');
    await userEvent.selectOptions(manager, 'user:default/ashwin-sarimin');
    expect(onChange).toHaveBeenCalledWith('engineeringManager', 'user:default/ashwin-sarimin');
  });

  it('lets several members be chosen and stores them as a comma-separated list', async () => {
    const onChange = vi.fn();
    render(<Harness onChange={onChange} />);

    const members = screen.getByLabelText('Team members') as HTMLSelectElement;
    expect(members.multiple).toBe(true);
    await userEvent.selectOptions(members, [
      'user:default/ashwin-sarimin',
      'user:default/vjera-rundberg',
    ]);
    expect(onChange).toHaveBeenLastCalledWith(
      'teamMembers',
      'user:default/ashwin-sarimin,user:default/vjera-rundberg'
    );
  });

  it('gives the request spec the same format as the text fields did', () => {
    const spec = teamOnboardingForm.toSpec(
      {
        ...teamOnboardingForm.initialValues,
        appName: 'pr-test',
        displayName: 'PR Test',
        productOwner: 'user:default/vjera-rundberg',
        teamMembers: 'user:default/ashwin-sarimin,user:default/vjera-rundberg',
      },
      { businessUnit: 'product' }
    );
    expect(spec.productOwner).toBe('user:default/vjera-rundberg');
    expect(spec.teamMembers).toEqual([
      'user:default/ashwin-sarimin',
      'user:default/vjera-rundberg',
    ]);
  });

  it('shows text fields without a note while the list loads', () => {
    result = { people: [], loading: true, error: false };
    render(<Form values={teamOnboardingForm.initialValues} errors={{}} onChange={vi.fn()} />);

    expect(screen.getByLabelText(/Product owner/).tagName).toBe('INPUT');
    expect(screen.queryByText(/could not be loaded/)).not.toBeInTheDocument();
  });

  it('falls back to text fields with a note when the list cannot be read', () => {
    result = { people: [], loading: false, error: true };
    render(<Form values={teamOnboardingForm.initialValues} errors={{}} onChange={vi.fn()} />);

    expect(screen.getByLabelText(/Product owner/).tagName).toBe('INPUT');
    expect(screen.getByLabelText('Engineering manager').tagName).toBe('INPUT');
    expect(screen.getByLabelText('Team members').tagName).toBe('INPUT');
    expect(screen.getAllByText(/could not be loaded/)).toHaveLength(3);
  });
});
