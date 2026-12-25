import { CircleAlertIcon } from 'lucide-react';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/button';
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog';

export interface ConfirmModalProps {
  open: boolean;
  title: string;
  description: ReactNode;
  confirmText?: string;
  danger?: boolean;
  loading?: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}

export function ConfirmModal({
  open,
  title,
  description,
  confirmText,
  danger = true,
  loading = false,
  onCancel,
  onConfirm,
}: ConfirmModalProps) {
  const { t } = useTranslation();

  return (
    <AlertDialog open={open} onOpenChange={(next) => { if (!next && !loading) onCancel(); }}>
      <AlertDialogContent>
        <AlertDialogTitle className="flex items-center gap-2">
          <CircleAlertIcon className="size-5 shrink-0 text-warning" />
          {title}
        </AlertDialogTitle>
        <AlertDialogDescription render={<div className="text-muted-foreground [overflow-wrap:anywhere]" />}>
          {description}
        </AlertDialogDescription>
        <div className="flex flex-wrap justify-end gap-3 pt-2">
          <AlertDialogCancel render={<Button variant="outline" className="min-w-24" disabled={loading} />}>
            {t('common.cancel')}
          </AlertDialogCancel>
          <Button
            variant={danger ? 'destructive' : 'default'}
            className="min-w-24"
            disabled={loading}
            onClick={onConfirm}
          >
            {loading ? t('common.loading') : confirmText ?? t('common.confirm')}
          </Button>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}
