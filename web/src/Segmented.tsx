import { Icon, IconName } from "./Icons";

export type SegmentedOption<Value extends string> = { value: Value; label: string; icon?: IconName };

export function Segmented<Value extends string>({
  name,
  legend,
  value,
  options,
  onChange,
}: {
  name: string;
  legend: string;
  value: Value;
  options: SegmentedOption<Value>[];
  onChange: (value: Value) => void;
}) {
  return (
    <fieldset className="segmented">
      <legend className="sr-only">{legend}</legend>
      {options.map((option) => (
        <label key={option.value} className="segment">
          <input type="radio" name={name} value={option.value} checked={value === option.value} onChange={() => onChange(option.value)} />
          {option.icon && <Icon name={option.icon} size={16} />}
          <span>{option.label}</span>
        </label>
      ))}
    </fieldset>
  );
}

export function Switch<Value extends string>({ label, title, value, options, onChange }: { label: string; title?: string; value: Value; options: SegmentedOption<Value>[]; onChange: (value: Value) => void }) {
  return (
    <div className="mode-switch" role="group" aria-label={label} title={title}>
      {options.map((option) => (
        <button key={option.value} type="button" aria-pressed={value === option.value} onClick={() => onChange(option.value)}>
          {option.label}
        </button>
      ))}
    </div>
  );
}
