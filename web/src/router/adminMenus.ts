export interface AdminMenuItem {
  key: string;
  labelKey: string;
  children?: AdminMenuItem[];
}

// Static code asset defining the 5 strict 4-character top-level domains
export const ADMIN_MENU_TREE: AdminMenuItem[] = [
  {
    key: '/dashboard',
    labelKey: 'menu.dashboard',
  },
  {
    key: '/billing',
    labelKey: 'menu.billing',
    children: [
      { key: '/billing/plans', labelKey: 'menu.billingPlans' },
      { key: '/billing/packs', labelKey: 'menu.billingPacks' },
      { key: '/billing/subscriptions', labelKey: 'menu.billingSubscriptions' },
      { key: '/billing/orders', labelKey: 'menu.billingOrders' },
      { key: '/billing/redeems', labelKey: 'menu.billingRedeems' },
      { key: '/billing/ledger', labelKey: 'menu.billingLedger' },
    ],
  },
  {
    key: '/models',
    labelKey: 'menu.models',
    children: [
      { key: '/models/catalog', labelKey: 'menu.modelsCatalog' },
      { key: '/models/providers', labelKey: 'menu.modelsProviders' },
      { key: '/models/tasks', labelKey: 'menu.modelsTasks' },
    ],
  },
  {
    key: '/content',
    labelKey: 'menu.content',
    children: [
      { key: '/content/prompts', labelKey: 'menu.contentPrompts' },
      { key: '/content/moderation', labelKey: 'menu.contentModeration' },
      { key: '/content/announcements', labelKey: 'menu.contentAnnouncements' },
      { key: '/content/releases', labelKey: 'menu.contentReleases' },
    ],
  },
  {
    key: '/system',
    labelKey: 'menu.system',
    children: [
      { key: '/system/users', labelKey: 'menu.systemUsers' },
      { key: '/system/roles', labelKey: 'menu.systemRoles' },
      { key: '/system/audit-logs', labelKey: 'menu.systemAuditLogs' },
      { key: '/system/settings', labelKey: 'menu.systemSettings' },
    ],
  },
];
