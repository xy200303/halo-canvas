import { createFileRoute } from '@tanstack/react-router';
import { SettingsPage } from '@/pages/system/SettingsPage';

export const Route = createFileRoute('/_authenticated/system/settings')({
  component: SettingsPage,
});
