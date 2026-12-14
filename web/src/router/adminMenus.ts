export type AdminIconKey =
  | 'dashboard'
  | 'billing'
  | 'crown'
  | 'thunderbolt'
  | 'idcard'
  | 'wallet'
  | 'gift'
  | 'account-book'
  | 'models'
  | 'appstore'
  | 'key'
  | 'monitor'
  | 'content'
  | 'file-text'
  | 'safety'
  | 'notification'
  | 'cloud-upload'
  | 'system'
  | 'team'
  | 'lock'
  | 'book'
  | 'audit'
  | 'sliders';

export interface AdminMenuItem {
  key: string;
  labelKey: string;
  icon: AdminIconKey;
  requiredPerm?: string;
  children?: AdminMenuItem[];
}

// Static code asset defining the 5 strict 4-character top-level domains + Casbin menu permission bindings
export const ADMIN_MENU_TREE: AdminMenuItem[] = [
  {
    key: '/dashboard',
    labelKey: 'menu.dashboard',
    icon: 'dashboard',
    requiredPerm: 'menu.dashboard',
  },
  {
    key: '/billing',
    labelKey: 'menu.billing',
    icon: 'billing',
    children: [
      { key: '/billing/plans', labelKey: 'menu.billingPlans', icon: 'crown', requiredPerm: 'menu.billing.plans' },
      { key: '/billing/packs', labelKey: 'menu.billingPacks', icon: 'thunderbolt', requiredPerm: 'menu.billing.packs' },
      {
        key: '/billing/subscriptions',
        labelKey: 'menu.billingSubscriptions',
        icon: 'idcard',
        requiredPerm: 'menu.billing.subscriptions',
      },
      { key: '/billing/orders', labelKey: 'menu.billingOrders', icon: 'wallet', requiredPerm: 'menu.billing.orders' },
      {
        key: '/billing/invoices',
        labelKey: 'menu.billingInvoices',
        icon: 'file-text',
        requiredPerm: 'menu.billing.invoices',
      },
      { key: '/billing/redeems', labelKey: 'menu.billingRedeems', icon: 'gift', requiredPerm: 'menu.billing.redeems' },
      {
        key: '/billing/ledger',
        labelKey: 'menu.billingLedger',
        icon: 'account-book',
        requiredPerm: 'menu.billing.ledger',
      },
    ],
  },
  {
    key: '/models',
    labelKey: 'menu.models',
    icon: 'models',
    children: [
      {
        key: '/models/providers',
        labelKey: 'menu.modelsProviders',
        icon: 'key',
        requiredPerm: 'menu.models.providers',
      },
      {
        key: '/models/catalog',
        labelKey: 'menu.modelsCatalog',
        icon: 'appstore',
        requiredPerm: 'menu.models.catalog',
      },
      { key: '/models/tasks', labelKey: 'menu.modelsTasks', icon: 'monitor', requiredPerm: 'menu.models.tasks' },
    ],
  },
  {
    key: '/content',
    labelKey: 'menu.content',
    icon: 'content',
    children: [
      {
        key: '/content/community',
        labelKey: 'menu.contentCommunity',
        icon: 'appstore',
        requiredPerm: 'menu.content.community',
      },
      {
        key: '/content/prompts',
        labelKey: 'menu.contentPrompts',
        icon: 'file-text',
        requiredPerm: 'menu.content.prompts',
      },
      {
        key: '/content/moderation',
        labelKey: 'menu.contentModeration',
        icon: 'safety',
        requiredPerm: 'menu.content.moderation',
      },
      {
        key: '/content/announcements',
        labelKey: 'menu.contentAnnouncements',
        icon: 'notification',
        requiredPerm: 'menu.content.announcements',
      },
      {
        key: '/content/releases',
        labelKey: 'menu.contentReleases',
        icon: 'cloud-upload',
        requiredPerm: 'menu.content.releases',
      },
    ],
  },
  {
    key: '/system',
    labelKey: 'menu.system',
    icon: 'system',
    children: [
      { key: '/system/users', labelKey: 'menu.systemUsers', icon: 'team', requiredPerm: 'menu.system.users' },
      { key: '/system/roles', labelKey: 'menu.systemRoles', icon: 'lock', requiredPerm: 'menu.system.roles' },
      { key: '/system/dicts', labelKey: 'menu.systemDicts', icon: 'book', requiredPerm: 'menu.system.dicts' },
      {
        key: '/system/audit-logs',
        labelKey: 'menu.systemAuditLogs',
        icon: 'audit',
        requiredPerm: 'menu.system.audit',
      },
      {
        key: '/system/settings',
        labelKey: 'menu.systemSettings',
        icon: 'sliders',
        requiredPerm: 'menu.system.settings',
      },
    ],
  },
];

export function filterAuthorizedMenuTree(
  permissions: readonly string[],
  nodes: readonly AdminMenuItem[] = ADMIN_MENU_TREE,
): AdminMenuItem[] {
  const permSet = new Set(permissions);
  const result: AdminMenuItem[] = [];

  for (const node of nodes) {
    if (node.children && node.children.length > 0) {
      const filteredChildren = filterAuthorizedMenuTree(permissions, node.children);
      if (filteredChildren.length > 0) {
        result.push({ ...node, children: filteredChildren });
      }
      continue;
    }
    if (!node.requiredPerm || permSet.has(node.requiredPerm)) {
      result.push(node);
    }
  }
  return result;
}

export function flattenAuthorizedLeafPaths(nodes: readonly AdminMenuItem[]): string[] {
  const out: string[] = [];
  for (const n of nodes) {
    if (n.children && n.children.length > 0) {
      out.push(...flattenAuthorizedLeafPaths(n.children));
    } else {
      out.push(n.key);
    }
  }
  return out;
}

export function findBreadcrumbChain(
  nodes: readonly AdminMenuItem[],
  targetPath: string,
): AdminMenuItem[] {
  for (const node of nodes) {
    if (node.key === targetPath && (!node.children || node.children.length === 0)) {
      return [node];
    }
    if (node.children && node.children.length > 0) {
      const sub = findBreadcrumbChain(node.children, targetPath);
      if (sub.length > 0) {
        return [node, ...sub];
      }
    }
  }
  return [];
}
