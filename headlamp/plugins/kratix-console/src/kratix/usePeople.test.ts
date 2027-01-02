import { renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { parsePeople, personRef, usePeople } from './usePeople';

const request = vi.fn();
vi.mock('@kinvolk/headlamp-plugin/lib/ApiProxy', () => ({
  request: (...args: unknown[]) => request(...args),
}));

const people = [
  { name: 'ashwin-sarimin', displayName: 'Ashwin Sarimin', businessUnit: 'platform' },
  { name: 'vjera-rundberg', displayName: 'Vjera Rundberg', businessUnit: 'product' },
];
const config = { peopleConfigMap: 'platform-people', requestNamespace: 'requests' };

describe('parsePeople', () => {
  it('reads the list from the people key', () => {
    expect(parsePeople({ people: JSON.stringify(people) })).toEqual(people);
  });

  it.each([
    ['no data', undefined],
    ['no people key', {}],
    ['not JSON', { people: 'not json' }],
    ['not a list', { people: '{"name":"x"}' }],
  ])('returns null for %s', (_label, data) => {
    expect(parsePeople(data)).toBeNull();
  });

  it('drops entries without a name or display name', () => {
    const data = { people: JSON.stringify([...people, { name: 'x' }, { displayName: 'Y' }, 7]) };
    expect(parsePeople(data)).toEqual(people);
  });
});

describe('personRef', () => {
  it('is the catalog entity ref that the Backstage person picker sends', () => {
    expect(personRef(people[0])).toBe('user:default/ashwin-sarimin');
  });
});

describe('usePeople', () => {
  beforeEach(() => {
    request.mockReset();
  });

  it('reads the ConfigMap named in the config, in the request namespace', async () => {
    request.mockResolvedValue({ data: { people: JSON.stringify(people) } });
    const { result } = renderHook(() => usePeople(config));
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(request).toHaveBeenCalledWith('/api/v1/namespaces/requests/configmaps/platform-people');
  });

  it('is loading, without error, until the ConfigMap arrives', () => {
    request.mockReturnValue(new Promise(() => {}));
    const { result } = renderHook(() => usePeople(config));
    expect(result.current).toEqual({ people: [], loading: true, error: false });
  });

  it('gives the people once loaded', async () => {
    request.mockResolvedValue({ data: { people: JSON.stringify(people) } });
    const { result } = renderHook(() => usePeople(config));
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current).toEqual({ people, loading: false, error: false });
  });

  it('gives an empty list and an error flag when the ConfigMap cannot be read', async () => {
    request.mockRejectedValue(new Error('forbidden'));
    const { result } = renderHook(() => usePeople(config));
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current).toEqual({ people: [], loading: false, error: true });
  });

  it('gives an empty list and an error flag when the content is broken', async () => {
    request.mockResolvedValue({ data: { people: 'not json' } });
    const { result } = renderHook(() => usePeople(config));
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current).toEqual({ people: [], loading: false, error: true });
  });
});
