import { createFileRoute } from '@tanstack/react-router';
import { ModerationPage } from '@/pages/content/ModerationPage';

export const Route = createFileRoute('/_authenticated/content/moderation')({
  component: ModerationPage,
});
