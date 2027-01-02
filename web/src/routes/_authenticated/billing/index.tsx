import { createFileRoute, redirect } from '@tanstack/react-router';
import { ADMIN_MENU_TREE, filterAuthorizedMenuTree, flattenAuthorizedLeafPaths } from '@/router/adminMenus';
import { useAdminStore } from '@/stores/useAdminStore';

export const Route = createFileRoute('/_authenticated/billing/')({
  beforeLoad: () => {
    const { permissions, role } = useAdminStore.getState();
    const leafs = flattenAuthorizedLeafPaths(filterAuthorizedMenuTree(permissions, ADMIN_MENU_TREE, role));
    throw redirect({ to: leafs.find((p) => p.startsWith('/billing/')) || '/billing/plans', replace: true });
  },
  component: () => null,
});
