import { useCallback, useEffect, useRef, useState } from 'react';

// 每次打开时挂载。Base UI 完成退场并归还焦点后再通知父级卸载（带 200ms 兜底防卡死），避免退出动画闪断。
export function useDialogClose(onClose: () => void, busy = false) {
  const [open, setOpen] = useState(true);
  const closedRef = useRef(false);
  const timerRef = useRef<number | null>(null);

  const finalizeClose = useCallback(() => {
    if (closedRef.current) return;
    closedRef.current = true;
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
    onClose();
  }, [onClose]);

  const requestClose = useCallback(() => {
    if (busy) return;
    setOpen(false);
    if (timerRef.current === null && typeof window !== 'undefined') {
      timerRef.current = window.setTimeout(finalizeClose, 200);
    }
  }, [busy, finalizeClose]);

  useEffect(
    () => () => {
      if (timerRef.current !== null) window.clearTimeout(timerRef.current);
    },
    [],
  );

  return {
    open,
    requestClose,
    dialogProps: {
      open,
      onOpenChange(next: boolean) {
        if (!next) requestClose();
      },
      onOpenChangeComplete(next: boolean) {
        if (!next) finalizeClose();
      },
    },
  };
}
