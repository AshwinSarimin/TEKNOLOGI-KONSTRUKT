import { request } from '@kinvolk/headlamp-plugin/lib/ApiProxy';
import { useEffect, useState } from 'react';
import { newGroupFullName } from './resourceGroupChoice';

// The ResourceGroupRequest objects are the only record of which Azure resource
// groups exist (promises/resource-group/promise.yaml). The Headlamp RBAC lets
// the business-unit groups list them in the request namespace.
const API = '/apis/marketplace.kratix.io/v1alpha1';

/** An Azure resource group a request created, by its full Azure name. */
export interface ResourceGroup {
  /** `teknologi-eur1-<environment>-<name>-rg`. */
  name: string;
  environment: string;
}

interface RawItem {
  metadata?: { deletionTimestamp?: string };
  spec?: { name?: string; environment?: string };
  status?: { resourceGroupName?: string };
}

/**
 * The groups of a `ResourceGroupRequest` list, sorted, each once. The Azure name
 * is the one the pipeline wrote to the status, or, before that, the one the
 * Promise builds from the spec. A request that is being deleted is dropped.
 * Returns null if the answer is not a list.
 */
export function parseResourceGroups(list: unknown): ResourceGroup[] | null {
  const items = (list as { items?: unknown } | null | undefined)?.items;
  if (!Array.isArray(items)) {
    return null;
  }
  const byName = new Map<string, ResourceGroup>();
  for (const item of items as RawItem[]) {
    const short = item?.spec?.name;
    const environment = item?.spec?.environment;
    if (typeof short !== 'string' || !short || typeof environment !== 'string' || !environment) {
      continue;
    }
    if (item.metadata?.deletionTimestamp) {
      continue;
    }
    const name = item.status?.resourceGroupName || newGroupFullName(environment, short);
    byName.set(name, { name, environment });
  }
  return [...byName.values()].sort((a, b) => a.name.localeCompare(b.name));
}

/** The groups of one environment. */
export const groupsForEnvironment = (groups: ResourceGroup[], environment: string) =>
  groups.filter(group => group.environment === environment);

export interface ResourceGroupsResult {
  /** Every group, or an empty list while loading and on error. */
  groups: ResourceGroup[];
  loading: boolean;
  /** True if the list could not be read. */
  error: boolean;
}

/**
 * The existing resource groups, read once with the signed-in user's token.
 * Filter by environment with `groupsForEnvironment`.
 */
export function useResourceGroups(namespace: string): ResourceGroupsResult {
  const [result, setResult] = useState<ResourceGroupsResult>({
    groups: [],
    loading: true,
    error: false,
  });

  useEffect(() => {
    let cancelled = false;
    request(`${API}/namespaces/${encodeURIComponent(namespace)}/resourcegrouprequests`)
      .then((list: unknown) => {
        const groups = parseResourceGroups(list);
        if (!cancelled) {
          setResult(
            groups === null
              ? { groups: [], loading: false, error: true }
              : { groups, loading: false, error: false }
          );
        }
      })
      .catch(() => {
        if (!cancelled) {
          setResult({ groups: [], loading: false, error: true });
        }
      });
    return () => {
      cancelled = true;
    };
  }, [namespace]);

  return result;
}
