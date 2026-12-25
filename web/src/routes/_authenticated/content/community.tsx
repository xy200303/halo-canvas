import { createFileRoute } from '@tanstack/react-router';
import { CommunityCanvasesPage } from '@/pages/content/CommunityCanvasesPage';

export const Route = createFileRoute('/_authenticated/content/community')({
  component: CommunityCanvasesPage,
});
