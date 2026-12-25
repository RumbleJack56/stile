import { useEffect, useRef, useState } from "react";

let region: HTMLElement | null = null;
let showToast: ((message: string, forMs: number) => () => void) | null = null;

const toastMs = 1600;

export function announce(message: string) {
  if (!region) return;
  region.textContent = "";
  requestAnimationFrame(() => {
    if (region) region.textContent = message;
  });
}

export function toast(message: string, forMs = toastMs): () => void {
  announce(message);
  return showToast?.(message, forMs) ?? (() => {});
}

export function Announcer() {
  const [message, setMessage] = useState("");
  const [shown, setShown] = useState(false);
  const timer = useRef(0);

  useEffect(() => {
    showToast = (next, forMs) => {
      clearTimeout(timer.current);
      setMessage(next);
      setShown(true);
      const own = window.setTimeout(() => setShown(false), forMs);
      timer.current = own;
      return () => {
        if (timer.current === own) setShown(false);
      };
    };
    return () => {
      showToast = null;
      clearTimeout(timer.current);
    };
  }, []);

  return (
    <>
      <div
        className="sr-only"
        role="status"
        ref={(element) => {
          region = element;
          return () => {
            region = null;
          };
        }}
      />
      <div className="toast" data-shown={shown || undefined} aria-hidden="true">
        {message}
      </div>
    </>
  );
}
