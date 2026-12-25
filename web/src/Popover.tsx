import { ReactNode, useId } from "react";
import { Icon, IconName } from "./Icons";

export function Popover({ icon, label, showLabel, className, children }: { icon: IconName; label: string; showLabel?: boolean; className?: string; children: ReactNode }) {
  const id = useId();
  return (
    <>
      <button type="button" className={showLabel ? "secondary pop-trigger" : "icon-button small pop-trigger"} popoverTarget={id} title={showLabel ? undefined : label}>
        <Icon name={icon} size={15} />
        <span className={showLabel ? undefined : "sr-only"}>{label}</span>
      </button>
      <div id={id} popover="auto" role="dialog" aria-label={label} className={className ? `pop ${className}` : "pop"}>
        {children}
      </div>
    </>
  );
}
