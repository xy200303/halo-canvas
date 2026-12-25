import { createFileRoute } from '@tanstack/react-router';
import { CatalogPage } from '@/pages/models/CatalogPage';

export const Route = createFileRoute('/_authenticated/models/catalog')({
  component: CatalogPage,
});
