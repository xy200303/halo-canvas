import { createFileRoute } from '@tanstack/react-router';
import { ReleasesPage } from '@/pages/content/ReleasesPage';

export const Route = createFileRoute('/_authenticated/content/releases')({
  component: ReleasesPage,
});
