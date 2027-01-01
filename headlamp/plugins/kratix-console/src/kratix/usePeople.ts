import { request } from '@kinvolk/headlamp-plugin/lib/ApiProxy';
import { useEffect, useState } from 'react';
import type { KratixPluginConfig } from './config';

/** A person of platform-model/organization/people/, as the `platform-people` ConfigMap lists them. */
export interface Person {
  name: string;
  displayName: string;
  businessUnit: string;
}

/**
 * The catalog entity ref of a person, as Backstage's person picker sends it
 * (`user:default/<name>`), so a request has the same value from either tool.
 */
export const personRef = (person: Pick<Person, 'name'>) => `user:default/${person.name}`;

/**
 * Reads the list from the ConfigMap's `people` key (a JSON list). Returns null
 * if the key is missing or is not a list; entries without a name or display
 * name are dropped.
 */
export function parsePeople(data: Record<string, string> | undefined): Person[] | null {
  const raw = data?.people;
  if (raw === undefined) {
    return null;
  }
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return null;
  }
  if (!Array.isArray(parsed)) {
    return null;
  }
  return parsed
    .filter(
      (p): p is Person =>
        typeof p === 'object' &&
        p !== null &&
        typeof p.name === 'string' &&
        p.name !== '' &&
        typeof p.displayName === 'string' &&
        p.displayName !== ''
    )
    .map(p => ({
      name: p.name,
      displayName: p.displayName,
      businessUnit: String(p.businessUnit ?? ''),
    }));
}

export interface PeopleResult {
  /** The people, or an empty list while loading and on error. */
  people: Person[];
  loading: boolean;
  /** True if the ConfigMap could not be read or its content is broken. */
  error: boolean;
}

/**
 * The people list for the owner, manager and member fields, read with the
 * signed-in user's token from the people ConfigMap (one `get` on that name).
 */
export function usePeople(
  config: Pick<KratixPluginConfig, 'peopleConfigMap' | 'requestNamespace'>
): PeopleResult {
  const [result, setResult] = useState<PeopleResult>({ people: [], loading: true, error: false });

  useEffect(() => {
    let cancelled = false;
    request(
      `/api/v1/namespaces/${encodeURIComponent(
        config.requestNamespace
      )}/configmaps/${encodeURIComponent(config.peopleConfigMap)}`
    )
      .then((configMap: { data?: Record<string, string> }) => {
        const people = parsePeople(configMap?.data);
        if (!cancelled) {
          setResult(
            people === null
              ? { people: [], loading: false, error: true }
              : { people, loading: false, error: false }
          );
        }
      })
      .catch(() => {
        if (!cancelled) {
          setResult({ people: [], loading: false, error: true });
        }
      });
    return () => {
      cancelled = true;
    };
  }, [config.peopleConfigMap, config.requestNamespace]);

  return result;
}
