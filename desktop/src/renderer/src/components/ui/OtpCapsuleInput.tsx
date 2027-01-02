import { useRef, type ClipboardEvent, type KeyboardEvent } from 'react';
import { motion } from 'motion/react';
import { cn } from '@infinite-canvas/plugin-sdk/ui/utils';
import { MOTION_POPOVER_SPRING } from '@workbench/components/ui/react-bits';

/**
 * LeiBox `otp-verification` inspired 6-digit tactile capsule verification input.
 * Supports digit entry auto-advance, backspace retreat, arrow navigation, full clipboard paste,
 * error shake feedback, and reduced-motion accessibility.
 */
export function OtpCapsuleInput({
  id,
  value,
  length = 6,
  disabled = false,
  invalid = false,
  onChange,
  className,
}: {
  id?: string;
  value: string;
  length?: number;
  disabled?: boolean;
  invalid?: boolean;
  onChange: (next: string) => void;
  className?: string;
}) {
  const refs = useRef<Array<HTMLInputElement | null>>([]);
  const digits = Array.from({ length }, (_, idx) => value[idx] ?? '');

  const focusAt = (index: number) => {
    const clamped = Math.max(0, Math.min(length - 1, index));
    refs.current[clamped]?.focus();
    refs.current[clamped]?.select();
  };

  const updateDigit = (index: number, raw: string) => {
    const clean = raw.replace(/\D/g, '');
    if (!clean) {
      const next = [...digits];
      next[index] = '';
      onChange(next.join(''));
      return;
    }
    const next = [...digits];
    for (let offset = 0; offset < clean.length && index + offset < length; offset += 1) {
      next[index + offset] = clean[offset];
    }
    onChange(next.join('').slice(0, length));
    const nextFocus = Math.min(length - 1, index + clean.length);
    focusAt(nextFocus);
  };

  const handleKeyDown = (index: number, event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Backspace') {
      if (digits[index]) {
        event.preventDefault();
        const next = [...digits];
        next[index] = '';
        onChange(next.join(''));
      } else if (index > 0) {
        event.preventDefault();
        const next = [...digits];
        next[index - 1] = '';
        onChange(next.join(''));
        focusAt(index - 1);
      }
    } else if (event.key === 'ArrowLeft' && index > 0) {
      event.preventDefault();
      focusAt(index - 1);
    } else if (event.key === 'ArrowRight' && index < length - 1) {
      event.preventDefault();
      focusAt(index + 1);
    }
  };

  const handlePaste = (index: number, event: ClipboardEvent<HTMLInputElement>) => {
    const pasted = event.clipboardData.getData('text').replace(/\D/g, '');
    if (!pasted) return;
    event.preventDefault();
    updateDigit(index, pasted);
  };

  const completed = digits.every((d) => d.length === 1);

  return (
    <motion.div
      animate={invalid ? { x: [0, -6, 6, -4, 4, 0] } : { x: 0 }}
      transition={{ duration: 0.28 }}
      className={cn('grid grid-cols-6 gap-1.5', className)}
    >
      {digits.map((digit, index) => (
        <motion.div
          key={index}
          initial={false}
          animate={{ scale: digit ? 1 : 0.985 }}
          transition={MOTION_POPOVER_SPRING}
          className="relative"
        >
          <input
            ref={(el) => {
              refs.current[index] = el;
            }}
            id={index === 0 ? id : undefined}
            type="text"
            inputMode="numeric"
            autoComplete={index === 0 ? 'one-time-code' : 'off'}
            maxLength={2}
            disabled={disabled}
            aria-label={`验证码第 ${index + 1} 位`}
            value={digit}
            onChange={(e) => updateDigit(index, e.target.value.slice(-1))}
            onKeyDown={(e) => handleKeyDown(index, e)}
            onPaste={(e) => handlePaste(index, e)}
            className={cn(
              'h-10 w-full rounded-[10px] border border-transparent bg-tile text-center font-mono text-[15px] font-semibold tabular-nums text-foreground transition-[background-color,border-color,box-shadow] duration-150 outline-none hover:bg-tile-hover focus-visible:border-ring/25 focus-visible:bg-card focus-visible:ring-3 focus-visible:ring-ring/12 disabled:opacity-50',
              digit && 'bg-card shadow-[0_1px_3px_rgb(0_0_0/0.06)]',
              completed && !invalid && 'border-success/35',
              invalid && 'border-destructive/45 bg-destructive/8',
            )}
          />
        </motion.div>
      ))}
    </motion.div>
  );
}
