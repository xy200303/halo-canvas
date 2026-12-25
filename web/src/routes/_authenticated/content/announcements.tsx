import { createFileRoute } from '@tanstack/react-router';
import { AnnouncementsPage } from '@/pages/content/AnnouncementsPage';

export const Route = createFileRoute('/_authenticated/content/announcements')({
  component: AnnouncementsPage,
});
