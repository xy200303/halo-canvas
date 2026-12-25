import { createFileRoute, redirect } from '@tanstack/react-router';

export const Route = createFileRoute('/_authenticated/content/')({
  beforeLoad: () => {
    throw redirect({ to: '/content/community', replace: true });
  },
  component: () => null,
});
