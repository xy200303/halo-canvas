import { useState, type ReactNode } from 'react';
import { Trash2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { ConfirmModal } from '@/components/common/ConfirmModal';
import { Button } from '@/components/ui/button';

interface Props {
  batch?: boolean;
  disabled?: boolean;
  hint?: string;
  label?: string;
  description?: ReactNode;
  onDelete: () => Promise<unknown>;
}

export function DeleteButton({ batch, disabled, hint, label, description, onDelete }: Props) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  return (
    <>
      <Button
        variant={batch ? 'destructive' : 'link'}
        size={batch ? 'default' : 'link'}
        className={batch ? undefined : 'text-destructive'}
        disabled={disabled || busy}
        title={hint}
        onClick={() => setOpen(true)}
      >
        <Trash2 />
        {label ?? t(batch ? 'common.batchDelete' : 'common.delete')}
      </Button>
      <ConfirmModal
        open={open}
        loading={busy}
        title={t('common.deleteConfirmTitle')}
        description={description ?? t('common.deleteConfirmDesc')}
        confirmText={t('common.delete')}
        onCancel={() => setOpen(false)}
        onConfirm={async () => {
          if (disabled || busy) return;
          setBusy(true);
          try {
            await onDelete();
            setOpen(false);
          } catch (err) {
            toast.error(err instanceof Error ? err.message : t('common.actionFailed'));
          } finally {
            setBusy(false);
          }
        }}
      />
    </>
  );
}
