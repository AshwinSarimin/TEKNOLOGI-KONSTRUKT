import { renderHook, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { groupsForEnvironment, parseResourceGroups, useResourceGroups } from './useResourceGroups';

const request = vi.fn();
vi.mock('@kinvolk/headlamp-plugin/lib/ApiProxy', () => ({
  request: (...args: unknown[]) => request(...args),
}));

const item = (
  name: string,
  environment: string,
  extra: Record<string, unknown> = {}
): Record<string, unknown> => ({
  metadata: { name: `${name}-${environment}-rg`, ...(extra.metadata as object) },
  spec: { name, environment },
  ...(extra.status ? { status: extra.status } : {}),
});

describe('parseResourceGroups', () => {
  it('names each group like the Promise does, teknologi-eur1-<environment>-<name>-rg', () => {
    expect(parseResourceGroups({ items: [item('platform', 'dev')] })).toEqual([
      { name: 'teknologi-eur1-dev-platform-rg', environment: 'dev' },
    ]);
  });

  it('prefers the name the pipeline wrote to the status', () => {
    const list = {
      items: [item('shop', 'tst', { status: { resourceGroupName: 'teknologi-eur1-tst-shop-rg' } })],
    };
    expect(parseResourceGroups(list)).toEqual([
      { name: 'teknologi-eur1-tst-shop-rg', environment: 'tst' },
    ]);
  });

  it('drops a request that is being deleted', () => {
    const list = {
      items: [
        item('gone', 'dev', { metadata: { deletionTimestamp: '2027-01-01T00:00:00Z' } }),
        item('kept', 'dev'),
      ],
    };
    expect(parseResourceGroups(list).map(g => g.name)).toEqual(['teknologi-eur1-dev-kept-rg']);
  });

  it('drops an entry without a name or environment, lists each group once, sorted', () => {
    const list = {
      items: [
        item('b', 'dev'),
        item('a', 'dev'),
        item('a', 'dev'),
        { spec: { name: 'x' } },
        { spec: { environment: 'dev' } },
        7,
      ],
    };
    expect(parseResourceGroups(list).map(g => g.name)).toEqual([
      'teknologi-eur1-dev-a-rg',
      'teknologi-eur1-dev-b-rg',
    ]);
  });

  it.each([[undefined], [null], [{}], [{ items: 'x' }]])('returns null for %j', list => {
    expect(parseResourceGroups(list)).toBeNull();
  });
});

describe('groupsForEnvironment', () => {
  it('keeps only the groups of that environment', () => {
    const groups = [
      { name: 'teknologi-eur1-dev-a-rg', environment: 'dev' },
      { name: 'teknologi-eur1-tst-a-rg', environment: 'tst' },
    ];
    expect(groupsForEnvironment(groups, 'tst')).toEqual([groups[1]]);
    expect(groupsForEnvironment(groups, 'prd')).toEqual([]);
  });
});

describe('useResourceGroups', () => {
  beforeEach(() => {
    request.mockReset();
  });

  it('lists the ResourceGroupRequests of the request namespace', async () => {
    request.mockResolvedValue({ items: [item('platform', 'dev')] });
    const { result } = renderHook(() => useResourceGroups('requests'));
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(request).toHaveBeenCalledWith(
      '/apis/marketplace.kratix.io/v1alpha1/namespaces/requests/resourcegrouprequests'
    );
    expect(result.current).toEqual({
      groups: [{ name: 'teknologi-eur1-dev-platform-rg', environment: 'dev' }],
      loading: false,
      error: false,
    });
  });

  it('is loading, without error, until the list arrives', () => {
    request.mockReturnValue(new Promise(() => {}));
    const { result } = renderHook(() => useResourceGroups('requests'));
    expect(result.current).toEqual({ groups: [], loading: true, error: false });
  });

  it('gives an empty list and an error flag when the list cannot be read', async () => {
    request.mockRejectedValue(new Error('forbidden'));
    const { result } = renderHook(() => useResourceGroups('requests'));
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current).toEqual({ groups: [], loading: false, error: true });
  });

  it('gives an error flag when the answer is not a list', async () => {
    request.mockResolvedValue({ kind: 'Status' });
    const { result } = renderHook(() => useResourceGroups('requests'));
    await waitFor(() => expect(result.current.loading).toBe(false));
    expect(result.current).toEqual({ groups: [], loading: false, error: true });
  });
});
