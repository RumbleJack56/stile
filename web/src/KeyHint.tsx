import { ActionId, keyCaps, useBindings } from "./keymap";

export function KeyHint({ action }: { action: ActionId }) {
  const binding = useBindings()(action);
  return (
    <>
      {keyCaps(binding).flat().map((key, index) => (
        <kbd key={index}>{key}</kbd>
      ))}
    </>
  );
}
