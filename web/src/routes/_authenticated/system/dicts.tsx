import { createFileRoute } from '@tanstack/react-router';
import { DictsPage } from '@/pages/system/DictsPage';

export const Route = createFileRoute('/_authenticated/system/dicts')({
  component: DictsPage,
});
