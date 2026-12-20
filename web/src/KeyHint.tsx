import { ActionId, useBindings } from "./keymap";

export function KeyHint({ action }: { action: ActionId }) {
  const binding = useBindings()(action);
  return (
    <>
      {binding.split(" ").map((key, index) => (
        <kbd key={index}>{key === "Escape" ? "Esc" : key}</kbd>
      ))}
    </>
  );
}
