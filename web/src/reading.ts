export function hunkElement(index: number): HTMLElement | null {
  return document.querySelector<HTMLElement>(`[data-hunk="${index}"]`);
}
