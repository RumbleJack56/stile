import { announce } from "./Announcer";
import { currentIndex } from "./reading";

export function flashArrival(element: Element) {
  element.classList.remove("arrived");
  void (element as HTMLElement).offsetWidth;
  element.classList.add("arrived");
  element.addEventListener("animationend", () => element.classList.remove("arrived"), { once: true });
}

export function moveTo(selector: string, direction: 1 | -1, noun: string, focusSelector: string) {
  const elements = [...document.querySelectorAll<HTMLElement>(selector)];
  if (elements.length === 0) {
    announce(`No ${noun.toLowerCase()}s to move through`);
    return;
  }
  const position = Math.min(elements.length - 1, Math.max(0, currentIndex(elements) + direction));
  const target = elements[position];
  target.querySelector<HTMLElement>(focusSelector)?.focus({ preventScroll: true });
  target.scrollIntoView({ block: "start" });
  flashArrival(target);
  announce(`${noun} ${position + 1} of ${elements.length}`);
}
