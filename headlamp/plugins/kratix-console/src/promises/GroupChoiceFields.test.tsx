import '@testing-library/jest-dom';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { FormValues } from '../kratix/form/types';
import { GroupChoiceFields } from './GroupChoiceFields';
import { GROUP_CHOICE_INITIAL } from './resourceGroupChoice';

const request = vi.fn();
vi.mock('@kinvolk/headlamp-plugin/lib/ApiProxy', () => ({
  request: (...args: unknown[]) => request(...args),
}));

const item = (name: string, environment: string, extra: Record<string, unknown> = {}) => ({
  metadata: { name: `${name}-${environment}`, ...extra },
  spec: { name, environment },
});
const list = (...items: unknown[]) => ({ items });

/** Keeps the values like the request page does. */
function Harness({
  initial,
  onChange,
}: {
  initial: FormValues;
  onChange?: (name: string, value: unknown) => void;
}) {
  const [values, setValues] = useState<FormValues>(initial);
  return (
    <GroupChoiceFields
      values={values}
      errors={{}}
      onChange={(name, value) => {
        setValues(current => ({ ...current, [name]: value }));
        onChange?.(name, value);
      }}
    />
  );
}

const start = (extra: FormValues = {}) => ({
  ...GROUP_CHOICE_INITIAL,
  environment: 'dev',
  ...extra,
});

describe('GroupChoiceFields with the live list of resource groups', () => {
  beforeEach(() => {
    request.mockReset();
  });

  it('offers the groups of the environment as a dropdown with the full Azure name as value', async () => {
    request.mockResolvedValue(
      list(
        item('platform', 'dev'),
        item('shop', 'dev'),
        item('shop', 'tst'),
        item('gone', 'dev', { deletionTimestamp: '2027-01-01T00:00:00Z' })
      )
    );
    const onChange = vi.fn();
    render(<Harness initial={start({ resourceGroupMode: 'existing' })} onChange={onChange} />);

    await waitFor(() =>
      expect(screen.getByLabelText(/Existing resource group/).tagName).toBe('SELECT')
    );
    const field = screen.getByLabelText(/Existing resource group/);
    const options = within(field)
      .getAllByRole('option')
      .map(o => (o as HTMLOptionElement).value);
    expect(options).toEqual(['', 'teknologi-eur1-dev-platform-rg', 'teknologi-eur1-dev-shop-rg']);

    await userEvent.selectOptions(field, 'teknologi-eur1-dev-shop-rg');
    expect(onChange).toHaveBeenCalledWith('existingResourceGroup', 'teknologi-eur1-dev-shop-rg');
  });

  it('offers a group of another environment only when that environment is chosen', async () => {
    request.mockResolvedValue(list(item('shop', 'tst')));
    render(<Harness initial={start({ resourceGroupMode: 'existing', environment: 'tst' })} />);
    await waitFor(() =>
      expect(screen.getByLabelText(/Existing resource group/).tagName).toBe('SELECT')
    );
    const field = screen.getByLabelText(/Existing resource group/);
    expect(within(field).getByRole('option', { name: 'teknologi-eur1-tst-shop-rg' })).toBeVisible();
  });

  it('clears a chosen group that is not in the list for the environment', async () => {
    request.mockResolvedValue(list(item('platform', 'dev')));
    const onChange = vi.fn();
    render(
      <Harness
        initial={start({
          resourceGroupMode: 'existing',
          existingResourceGroup: 'teknologi-eur1-tst-shop-rg',
        })}
        onChange={onChange}
      />
    );
    await waitFor(() => expect(onChange).toHaveBeenCalledWith('existingResourceGroup', ''));
  });

  it('offers only a new group when no group exists for the environment', async () => {
    request.mockResolvedValue(list(item('shop', 'tst')));
    render(<Harness initial={start()} />);
    await waitFor(() => {
      const mode = screen.getByLabelText(/^Resource group/);
      expect(within(mode).queryByRole('option', { name: /existing/i })).not.toBeInTheDocument();
    });
    expect(screen.getByLabelText(/New resource group name/)).toBeInTheDocument();
  });

  it('says so when "existing" is already chosen and no group exists', async () => {
    request.mockResolvedValue(list());
    render(<Harness initial={start({ resourceGroupMode: 'existing' })} />);
    expect(await screen.findByText(/No resource group exists for dev yet/)).toBeInTheDocument();
  });

  it('keeps "existing" as an option while the list loads', () => {
    request.mockReturnValue(new Promise(() => {}));
    render(<Harness initial={start()} />);
    const mode = screen.getByLabelText(/^Resource group/);
    expect(within(mode).getByRole('option', { name: /existing/i })).toBeInTheDocument();
  });

  it('falls back to a text field with a note when the list cannot be read', async () => {
    request.mockRejectedValue(new Error('forbidden'));
    render(<Harness initial={start({ resourceGroupMode: 'existing' })} />);
    expect(await screen.findByText(/could not be loaded/)).toBeInTheDocument();
    expect(screen.getByLabelText(/Existing resource group/).tagName).toBe('INPUT');
    const mode = screen.getByLabelText(/^Resource group/);
    expect(within(mode).getByRole('option', { name: /existing/i })).toBeInTheDocument();
  });
});
