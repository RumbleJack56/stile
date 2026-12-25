import { ReactNode, useId } from "react";
import { Icon, IconName } from "./Icons";

type Props = { icon?: IconName; label: string; showLabel?: boolean; trigger?: string; className?: string; children: ReactNode };

export function Popover({ icon, label, showLabel, trigger = showLabel ? "secondary" : "icon-button small", className, children }: Props) {
  const id = useId();
  return (
    <>
      <button type="button" className={`${trigger} pop-trigger`} popoverTarget={id} title={showLabel ? undefined : label}>
        {icon && <Icon name={icon} size={15} />}
        <span className={showLabel ? undefined : "sr-only"}>{label}</span>
      </button>
      <div id={id} popover="auto" role="dialog" aria-label={label} className={className ? `pop ${className}` : "pop"}>
        {children}
      </div>
    </>
  );
}
