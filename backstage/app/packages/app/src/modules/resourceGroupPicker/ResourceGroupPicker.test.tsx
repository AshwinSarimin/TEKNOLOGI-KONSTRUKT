import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import '@testing-library/jest-dom';
import type { ComponentProps } from 'react';
import { ResourceGroupPicker } from './ResourceGroupPicker';

type Props = ComponentProps<typeof ResourceGroupPicker>;

const fetchMock = jest.fn();
// The field uses only these three exports of the package.
jest.mock('@backstage/frontend-plugin-api', () => ({
  discoveryApiRef: { id: 'core.discovery' },
  fetchApiRef: { id: 'core.fetch' },
  useApi: (ref: { id: string }) =>
    ref.id === 'core.discovery'
      ? { getBaseUrl: async () => 'http://backend/api/resource-groups' }
      : { fetch: (...args: unknown[]) => fetchMock(...args) },
}));

const answer = (
  groups: { name: string; environment: string; businessUnit: string }[],
) => fetchMock.mockResolvedValue({ ok: true, json: async () => groups });

const props = (over: Record<string, unknown> = {}): Props =>
  ({
    formData: undefined,
    onChange: jest.fn(),
    rawErrors: [],
    required: true,
    schema: { title: 'Existing resource group', description: 'Choose one.' },
    formContext: { formData: { environment: 'dev' } },
    ...over,
  } as unknown as Props);

describe('ResourceGroupPicker', () => {
  beforeEach(() => fetchMock.mockReset());

  it('asks the backend for the groups of the environment on the form', async () => {
    answer([]);
    render(<ResourceGroupPicker {...props()} />);
    await waitFor(() => expect(fetchMock).toHaveBeenCalled());
    expect(fetchMock).toHaveBeenCalledWith(
      'http://backend/api/resource-groups/groups?environment=dev',
    );
  });

  it('asks for every environment when the form has none yet (the onboarding wizard)', async () => {
    answer([]);
    render(
      <ResourceGroupPicker {...props({ formContext: { formData: {} } })} />,
    );
    await waitFor(() => expect(fetchMock).toHaveBeenCalled());
    expect(fetchMock).toHaveBeenCalledWith(
      'http://backend/api/resource-groups/groups',
    );
  });

  it('shows the groups in a select and sends the full Azure name', async () => {
    answer([
      {
        name: 'teknologi-eur1-dev-platform-rg',
        environment: 'dev',
        businessUnit: 'platform',
      },
      {
        name: 'teknologi-eur1-dev-shop-rg',
        environment: 'dev',
        businessUnit: 'product',
      },
    ]);
    const onChange = jest.fn();
    render(<ResourceGroupPicker {...props({ onChange })} />);
    await waitFor(() =>
      expect(screen.getByLabelText(/Existing resource group/).tagName).toBe(
        'SELECT',
      ),
    );
    const field = screen.getByLabelText(/Existing resource group/);
    expect(
      within(field)
        .getAllByRole('option')
        .map(o => (o as HTMLOptionElement).value),
    ).toEqual([
      '',
      'teknologi-eur1-dev-platform-rg',
      'teknologi-eur1-dev-shop-rg',
    ]);
    await userEvent.selectOptions(field, 'teknologi-eur1-dev-shop-rg');
    expect(onChange).toHaveBeenCalledWith('teknologi-eur1-dev-shop-rg');
  });

  it('keeps the selected value', async () => {
    answer([
      {
        name: 'teknologi-eur1-dev-shop-rg',
        environment: 'dev',
        businessUnit: 'product',
      },
    ]);
    render(
      <ResourceGroupPicker
        {...props({ formData: 'teknologi-eur1-dev-shop-rg' })}
      />,
    );
    await waitFor(() =>
      expect(screen.getByLabelText(/Existing resource group/).tagName).toBe(
        'SELECT',
      ),
    );
    const field = screen.getByLabelText(/Existing resource group/);
    expect((field as HTMLSelectElement).value).toBe(
      'teknologi-eur1-dev-shop-rg',
    );
  });

  it('clears a chosen group that is not in the list', async () => {
    answer([
      {
        name: 'teknologi-eur1-dev-shop-rg',
        environment: 'dev',
        businessUnit: 'product',
      },
    ]);
    const onChange = jest.fn();
    render(
      <ResourceGroupPicker
        {...props({ onChange, formData: 'teknologi-eur1-tst-old-rg' })}
      />,
    );
    await waitFor(() => expect(onChange).toHaveBeenCalledWith(undefined));
  });

  it('says so when no group exists and lets the name be typed', async () => {
    answer([]);
    const onChange = jest.fn();
    render(<ResourceGroupPicker {...props({ onChange })} />);
    expect(
      await screen.findByText(/No resource group exists/),
    ).toBeInTheDocument();
    const field = screen.getByLabelText(/Existing resource group/);
    expect(field.tagName).toBe('INPUT');
    await userEvent.type(field, 'x');
    expect(onChange).toHaveBeenCalledWith('x');
  });

  it('falls back to a text field with a note when the list cannot be read', async () => {
    fetchMock.mockResolvedValue({ ok: false, status: 502 });
    render(<ResourceGroupPicker {...props()} />);
    expect(await screen.findByText(/could not be loaded/)).toBeInTheDocument();
    expect(screen.getByLabelText(/Existing resource group/).tagName).toBe(
      'INPUT',
    );
  });

  it('also falls back when the request itself fails', async () => {
    fetchMock.mockRejectedValue(new Error('network'));
    render(<ResourceGroupPicker {...props()} />);
    expect(await screen.findByText(/could not be loaded/)).toBeInTheDocument();
  });
});
