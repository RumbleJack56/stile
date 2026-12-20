import { KeyboardEvent, PointerEvent, useRef } from "react";

const keyStep = 16;
const keyStepLarge = 64;

export function Resizer({
  label,
  value,
  min,
  max,
  fallback,
  onChange,
}: {
  label: string;
  value: number;
  min: number;
  max: number;
  fallback: number;
  onChange: (value: number) => void;
}) {
  const drag = useRef<{ startX: number; startValue: number } | null>(null);

  function begin(event: PointerEvent<HTMLDivElement>) {
    if (event.button !== 0) return;
    event.currentTarget.setPointerCapture(event.pointerId);
    drag.current = { startX: event.clientX, startValue: value };
    document.documentElement.dataset.resizing = "";
  }

  function move(event: PointerEvent<HTMLDivElement>) {
    if (!drag.current) return;
    onChange(drag.current.startValue + event.clientX - drag.current.startX);
  }

  function end() {
    drag.current = null;
    delete document.documentElement.dataset.resizing;
  }

  function press(event: KeyboardEvent<HTMLDivElement>) {
    const step = event.shiftKey ? keyStepLarge : keyStep;
    const next = { ArrowLeft: value - step, ArrowRight: value + step, Home: min, End: max }[event.key];
    if (next === undefined) return;
    event.preventDefault();
    onChange(next);
  }

  return (
    <div
      className="resizer"
      role="separator"
      aria-orientation="vertical"
      aria-label={label}
      aria-valuemin={min}
      aria-valuemax={max}
      aria-valuenow={Math.round(value)}
      tabIndex={0}
      onPointerDown={begin}
      onPointerMove={move}
      onPointerUp={end}
      onPointerCancel={end}
      onKeyDown={press}
      onDoubleClick={() => onChange(fallback)}
    />
  );
}
