import { ReactNode, useId } from "react";
import { Icon, IconName } from "./Icons";

export function Popover({ icon, label, className, children }: { icon: IconName; label: string; className?: string; children: ReactNode }) {
  const id = useId();
  return (
    <>
      <button type="button" className="icon-button small pop-trigger" popoverTarget={id} title={label}>
        <Icon name={icon} size={15} />
        <span className="sr-only">{label}</span>
      </button>
      <div id={id} popover="auto" role="dialog" aria-label={label} className={className ? `pop ${className}` : "pop"}>
        {children}
      </div>
    </>
  );
}
