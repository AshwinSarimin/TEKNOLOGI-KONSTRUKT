import {
  coreServices,
  createBackendPlugin,
  type HttpAuthService,
  type UserInfoService,
} from '@backstage/backend-plugin-api';
import { KubeConfig, KubernetesObjectApi } from '@kubernetes/client-node';
import type { NextFunction, Request, Response } from 'express';
import { ADMIN_BUSINESS_UNIT } from './accessLevels.generated';

// The ResourceGroupRequest objects are the only record of which Azure resource
// groups exist (promises/resource-group/promise.yaml). This route lists them for
// the custom field "ResourceGroupPicker" of the Backstage templates. It reads the
// cluster with the service account backstage/default, whose rights are wider than
// any one user's, so the route itself limits the answer to the business units of
// the signed-in user (the teknologi.io/business-unit label of each request).
const API_VERSION = 'marketplace.kratix.io/v1alpha1';
const KIND = 'ResourceGroupRequest';
const NAMESPACE = 'kratix-workloads';
const BUSINESS_UNIT_LABEL = 'teknologi.io/business-unit';
const ENVIRONMENTS = ['dev', 'tst', 'acc', 'prd'];

export interface ResourceGroupRequest {
  metadata?: {
    name?: string;
    labels?: Record<string, string>;
    deletionTimestamp?: string | Date;
  };
  spec?: { name?: string; environment?: string };
  status?: { resourceGroupName?: string };
}

export interface ResourceGroupOption {
  /** The full Azure name, `teknologi-eur1-<environment>-<name>-rg`. */
  name: string;
  environment: string;
  businessUnit: string;
}

interface Filter {
  /** Only the groups of this environment; every environment if unset. */
  environment?: string;
  /** The business units (Backstage group names) of the signed-in user. */
  businessUnits: string[];
  /** Members of the admin business unit see every group. */
  isAdmin: boolean;
}

/**
 * The groups a user may pick: each once, sorted, not being deleted, of the
 * requested environment, and labelled with one of the user's business units
 * (an admin sees all, also requests without a label). The Azure name is the one
 * the pipeline wrote to the status or, before that, the one the Promise builds.
 */
export function listResourceGroups(
  requests: ResourceGroupRequest[],
  filter: Filter,
): ResourceGroupOption[] {
  const byName = new Map<string, ResourceGroupOption>();
  for (const request of requests) {
    const short = request.spec?.name;
    const environment = request.spec?.environment;
    if (!short || !environment || request.metadata?.deletionTimestamp) {
      continue;
    }
    if (filter.environment && environment !== filter.environment) {
      continue;
    }
    const businessUnit = request.metadata?.labels?.[BUSINESS_UNIT_LABEL] ?? '';
    if (!filter.isAdmin && !filter.businessUnits.includes(businessUnit)) {
      continue;
    }
    const name =
      request.status?.resourceGroupName ||
      `teknologi-eur1-${environment}-${short}-rg`;
    byName.set(name, { name, environment, businessUnit });
  }
  return [...byName.values()].sort((a, b) => a.name.localeCompare(b.name));
}

interface HandlerDeps {
  httpAuth: HttpAuthService;
  userInfo: UserInfoService;
  listRequests: () => Promise<ResourceGroupRequest[]>;
}

/** `GET /groups?environment=dev` for the signed-in user. Other requests pass on. */
export function createResourceGroupsHandler(deps: HandlerDeps) {
  return async (req: Request, res: Response, next: NextFunction) => {
    if (req.method !== 'GET' || req.path !== '/groups') {
      next();
      return;
    }
    const environment =
      typeof req.query.environment === 'string'
        ? req.query.environment
        : undefined;
    if (environment !== undefined && !ENVIRONMENTS.includes(environment)) {
      res
        .status(400)
        .json({ error: 'environment must be dev, tst, acc or prd' });
      return;
    }
    const credentials = await deps.httpAuth.credentials(req, {
      allow: ['user'],
    });
    const { ownershipEntityRefs } = await deps.userInfo.getUserInfo(
      credentials,
    );
    const businessUnits = ownershipEntityRefs
      .filter(ref => ref.startsWith('group:default/'))
      .map(ref => ref.slice('group:default/'.length));
    let requests: ResourceGroupRequest[];
    try {
      requests = await deps.listRequests();
    } catch {
      // No cluster detail to the browser.
      res
        .status(502)
        .json({ error: 'The list of resource groups could not be read' });
      return;
    }
    res.json(
      listResourceGroups(requests, {
        environment,
        businessUnits,
        isAdmin: businessUnits.includes(ADMIN_BUSINESS_UNIT),
      }),
    );
  };
}

/** Backend plugin `resource-groups`: the route above at `/api/resource-groups/groups`. */
export const resourceGroupsPlugin = createBackendPlugin({
  pluginId: 'resource-groups',
  register(env) {
    env.registerInit({
      deps: {
        httpRouter: coreServices.httpRouter,
        httpAuth: coreServices.httpAuth,
        userInfo: coreServices.userInfo,
      },
      async init({ httpRouter, httpAuth, userInfo }) {
        httpRouter.use(
          createResourceGroupsHandler({
            httpAuth,
            userInfo,
            // Loaded at the first request, not at start-up: outside a cluster
            // (local runs, tests) there is no service account to load.
            listRequests: async () => {
              const kubeConfig = new KubeConfig();
              kubeConfig.loadFromCluster();
              const api = KubernetesObjectApi.makeApiClient(kubeConfig);
              const list = await api.list(API_VERSION, KIND, NAMESPACE);
              return list.items as ResourceGroupRequest[];
            },
          }),
        );
      },
    });
  },
});
