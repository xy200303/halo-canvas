import { createFileRoute, redirect } from '@tanstack/react-router';

export const Route = createFileRoute('/_authenticated/models/')({
  beforeLoad: () => {
    throw redirect({ to: '/models/providers', replace: true });
  },
  component: () => null,
});
