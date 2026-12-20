export function readingLine(): number {
  return Math.max(140, window.innerHeight * 0.45);
}

export function hunkElements(): HTMLElement[] {
  return [...document.querySelectorAll<HTMLElement>("[data-hunk]")];
}

export function currentIndex(elements: Element[]): number {
  const line = readingLine();
  let index = -1;
  elements.forEach((element, position) => {
    if (element.getBoundingClientRect().top <= line) index = position;
  });
  const focused = elements.findIndex((element) => element.contains(document.activeElement));
  if (focused !== -1) {
    const { top, bottom } = elements[focused].getBoundingClientRect();
    if (top < window.innerHeight && bottom > 0) index = focused;
  }
  return index;
}
