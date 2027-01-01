import type {
  HttpAuthService,
  UserInfoService,
} from '@backstage/backend-plugin-api';
import {
  createResourceGroupsHandler,
  listResourceGroups,
  type ResourceGroupRequest,
} from './resourceGroups';

const item = (
  name: string,
  environment: string,
  businessUnit: string | undefined,
  extra: Partial<ResourceGroupRequest> = {},
): ResourceGroupRequest => ({
  metadata: {
    name: `${name}-${environment}-rg`,
    ...(businessUnit
      ? { labels: { 'teknologi.io/business-unit': businessUnit } }
      : {}),
    ...extra.metadata,
  },
  spec: { name, environment },
  ...(extra.status ? { status: extra.status } : {}),
});

const items = [
  item('platform', 'dev', 'platform'),
  item('shop', 'dev', 'product'),
  item('shop', 'tst', 'product'),
  item('lab', 'dev', 'research'),
  item('nolabel', 'dev', undefined),
];

const names = (result: { name: string }[]) => result.map(r => r.name);

describe('listResourceGroups', () => {
  it('returns the groups of the requested environment and the user business units', () => {
    const result = listResourceGroups(items, {
      environment: 'dev',
      businessUnits: ['product'],
      isAdmin: false,
    });
    expect(result).toEqual([
      {
        name: 'teknologi-eur1-dev-shop-rg',
        environment: 'dev',
        businessUnit: 'product',
      },
    ]);
  });

  it('returns every environment when none is requested', () => {
    const result = listResourceGroups(items, {
      businessUnits: ['product'],
      isAdmin: false,
    });
    expect(names(result)).toEqual([
      'teknologi-eur1-dev-shop-rg',
      'teknologi-eur1-tst-shop-rg',
    ]);
  });

  it('returns groups of all business units to an admin, also those without a label', () => {
    const result = listResourceGroups(items, {
      environment: 'dev',
      businessUnits: ['platform'],
      isAdmin: true,
    });
    expect(names(result)).toEqual([
      'teknologi-eur1-dev-lab-rg',
      'teknologi-eur1-dev-nolabel-rg',
      'teknologi-eur1-dev-platform-rg',
      'teknologi-eur1-dev-shop-rg',
    ]);
  });

  it('returns nothing to a user without a business unit, and nothing unlabelled to a member', () => {
    expect(
      listResourceGroups(items, { businessUnits: [], isAdmin: false }),
    ).toEqual([]);
    const member = listResourceGroups(items, {
      businessUnits: ['platform'],
      isAdmin: false,
    });
    expect(names(member)).toEqual(['teknologi-eur1-dev-platform-rg']);
  });

  it('prefers the Azure name from the status and drops a request that is being deleted', () => {
    const list = [
      item('shop', 'dev', 'product', {
        status: { resourceGroupName: 'teknologi-eur1-dev-shop-renamed-rg' },
      }),
      item('gone', 'dev', 'product', {
        metadata: { name: 'gone', deletionTimestamp: '2027-01-01T00:00:00Z' },
      }),
    ];
    const result = listResourceGroups(list, {
      businessUnits: ['product'],
      isAdmin: false,
    });
    expect(names(result)).toEqual(['teknologi-eur1-dev-shop-renamed-rg']);
  });

  it('skips entries without a name or an environment and lists each group once', () => {
    const list = [
      item('a', 'dev', 'product'),
      item('a', 'dev', 'product'),
      {
        metadata: { name: 'x' },
        spec: { environment: 'dev' },
      } as ResourceGroupRequest,
      { metadata: { name: 'y' }, spec: { name: 'y' } } as ResourceGroupRequest,
    ];
    const result = listResourceGroups(list, {
      businessUnits: ['product'],
      isAdmin: true,
    });
    expect(names(result)).toEqual(['teknologi-eur1-dev-a-rg']);
  });
});

function setup(ownership: string[], list = items) {
  const httpAuth = {
    credentials: jest.fn().mockResolvedValue({ principal: { type: 'user' } }),
  } as unknown as HttpAuthService;
  const userInfo = {
    getUserInfo: jest
      .fn()
      .mockResolvedValue({ ownershipEntityRefs: ownership }),
  } as unknown as UserInfoService;
  const listRequests = jest.fn().mockResolvedValue(list);
  const handler = createResourceGroupsHandler({
    httpAuth,
    userInfo,
    listRequests,
  });
  const res = {
    statusCode: 200,
    body: undefined as unknown,
    status(code: number) {
      this.statusCode = code;
      return this;
    },
    json(body: unknown) {
      this.body = body;
      return this;
    },
  };
  const next = jest.fn();
  const call = async (
    query: Record<string, unknown> = {},
    path = '/groups',
    method = 'GET',
  ) => {
    await handler({ method, path, query } as never, res as never, next);
    return res;
  };
  return { call, httpAuth, listRequests, next };
}

describe('the resource groups route', () => {
  it('asks for a signed-in user and answers with the groups of their business units', async () => {
    const { call, httpAuth } = setup([
      'user:default/vjera-rundberg',
      'group:default/product',
    ]);
    const res = await call({ environment: 'dev' });
    expect(httpAuth.credentials).toHaveBeenCalledWith(expect.anything(), {
      allow: ['user'],
    });
    expect(res.statusCode).toBe(200);
    expect(res.body).toEqual([
      {
        name: 'teknologi-eur1-dev-shop-rg',
        environment: 'dev',
        businessUnit: 'product',
      },
    ]);
  });

  it('gives the admin business unit every group', async () => {
    const { call } = setup(['group:default/platform']);
    const res = await call({ environment: 'dev' });
    expect((res.body as { name: string }[]).length).toBe(4);
  });

  it('answers an empty list to a user who is in no group', async () => {
    const { call } = setup([]);
    const res = await call({});
    expect(res.body).toEqual([]);
  });

  it('refuses an environment that is not dev, tst, acc or prd', async () => {
    const { call, listRequests } = setup(['group:default/product']);
    const res = await call({ environment: 'qa' });
    expect(res.statusCode).toBe(400);
    expect(listRequests).not.toHaveBeenCalled();
  });

  it('does not touch other paths or methods', async () => {
    const { call, next, httpAuth } = setup(['group:default/product']);
    await call({}, '/other');
    await call({}, '/groups', 'POST');
    expect(next).toHaveBeenCalledTimes(2);
    expect(httpAuth.credentials).not.toHaveBeenCalled();
  });

  it('answers 502 without details when the cluster cannot be read', async () => {
    const { call, listRequests } = setup(['group:default/product']);
    listRequests.mockRejectedValue(new Error('secret cluster detail'));
    const res = await call({});
    expect(res.statusCode).toBe(502);
    expect(JSON.stringify(res.body)).not.toContain('secret');
  });
});
