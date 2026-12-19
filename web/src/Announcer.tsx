let region: HTMLElement | null = null;

export function announce(message: string) {
  if (!region) return;
  region.textContent = "";
  requestAnimationFrame(() => {
    if (region) region.textContent = message;
  });
}

export function Announcer() {
  return (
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
  );
}
