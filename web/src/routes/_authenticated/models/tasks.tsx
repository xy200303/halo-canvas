import { createFileRoute } from '@tanstack/react-router';
import { TasksPage } from '@/pages/models/TasksPage';

export const Route = createFileRoute('/_authenticated/models/tasks')({
  component: TasksPage,
});
