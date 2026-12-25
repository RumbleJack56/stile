import { useEffect, useState, useSyncExternalStore } from "react";
import { IconName } from "./Icons";

export const paletteGroups = ["Go to", "Sessions", "Commits", "Files", "Hunks", "Actions", "Appearance"] as const;

export type PaletteItem = {
  id: string;
  group: (typeof paletteGroups)[number];
  label: string;
  detail?: string;
  keys?: string;
  icon?: IconName;
  run: () => void;
};

type Registration = { items: PaletteItem[] };

const registrations = new Set<Registration>();
const listeners = new Set<() => void>();
let snapshot: PaletteItem[] = [];

function publish() {
  snapshot = [...registrations].flatMap((registration) =>
    registration.items.map((item) => ({ ...item, run: () => registration.items.find(({ id }) => id === item.id)?.run() })),
  );
  listeners.forEach((listener) => listener());
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function useRegisteredPaletteItems(): PaletteItem[] {
  return useSyncExternalStore(subscribe, () => snapshot);
}

export function usePaletteItems(items: PaletteItem[]) {
  const [registration] = useState<Registration>({ items });
  registration.items = items;
  const signature = items.map((item) => [item.id, item.group, item.label, item.detail ?? "", item.keys ?? ""].join("|")).join(";");

  useEffect(() => {
    registrations.add(registration);
    publish();
    return () => {
      registrations.delete(registration);
      publish();
    };
  }, [registration, signature]);
}

export function searchItems(items: PaletteItem[], query: string): PaletteItem[] {
  const tokens = query.toLowerCase().split(/\s+/).filter(Boolean);
  const groupOrder = (item: PaletteItem) => paletteGroups.indexOf(item.group);
  if (tokens.length === 0) {
    const shown = new Map<string, number>();
    return items
      .filter((item) => {
        const count = (shown.get(item.group) ?? 0) + 1;
        shown.set(item.group, count);
        return count <= 6;
      })
      .sort((first, second) => groupOrder(first) - groupOrder(second));
  }
  return items
    .map((item) => {
      const text = `${item.label} ${item.detail ?? ""}`.toLowerCase();
      const positions = tokens.map((token) => text.indexOf(token));
      const score = positions.some((position) => position === -1) ? -1 : positions.reduce((sum, position) => sum + position, 0) + item.label.length / 100;
      return { item, score };
    })
    .filter((entry) => entry.score >= 0)
    .sort((first, second) => groupOrder(first.item) - groupOrder(second.item) || first.score - second.score)
    .slice(0, 40)
    .map((entry) => entry.item);
}
