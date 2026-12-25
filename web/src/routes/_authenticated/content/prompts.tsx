import { createFileRoute } from '@tanstack/react-router';
import { PromptsPage } from '@/pages/content/PromptsPage';

export const Route = createFileRoute('/_authenticated/content/prompts')({
  component: PromptsPage,
});
