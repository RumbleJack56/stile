// An X/Y counter: drawn as "2/3", read aloud as the spoken words.
export function Fraction({ value, total, spoken, title }: { value: number; total: number; spoken: string; title?: string }) {
  return (
    <span className="fraction" title={title}>
      <span aria-hidden="true">
        {value}/{total}
      </span>
      <span className="sr-only">{spoken}</span>
    </span>
  );
}
