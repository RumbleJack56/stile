import { ReactNode, Ref } from "react";

type Block = { kind: "text"; lines: string[] } | { kind: "list"; items: string[]; ordered: boolean; start: number } | { kind: "code"; lines: string[] };

const itemStart = /^\s{0,3}([-*]|\d{1,2}[.)])\s+(.*)$/;
const codeStart = /^(\s{4,}|\t)/;

function blocksOf(paragraph: string): Block[] {
  const blocks: Block[] = [];
  for (const line of paragraph.split("\n")) {
    const last = blocks.at(-1);
    const item = itemStart.exec(line);
    if (item) {
      const ordered = /\d/.test(item[1]);
      if (last?.kind === "list" && last.ordered === ordered) last.items.push(item[2].trim());
      else blocks.push({ kind: "list", items: [item[2].trim()], ordered, start: ordered ? parseInt(item[1], 10) : 1 });
    } else if (last?.kind === "list" && /^\s+\S/.test(line)) {
      last.items[last.items.length - 1] += ` ${line.trim()}`;
    } else if (codeStart.test(line)) {
      if (last?.kind === "code") last.lines.push(line);
      else blocks.push({ kind: "code", lines: [line] });
    } else if (last?.kind === "text") {
      last.lines.push(line.trim());
    } else {
      blocks.push({ kind: "text", lines: [line.trim()] });
    }
  }
  return blocks;
}

export function Prose({ text, className, ref }: { text: string; className: string; ref?: Ref<HTMLDivElement> }) {
  const paragraphs = text
    .replace(/\r\n?/g, "\n")
    .split(/\n\s*\n/)
    .map((paragraph) => paragraph.replace(/\s+$/, ""))
    .filter((paragraph) => paragraph.trim() !== "");
  const nodes: ReactNode[] = paragraphs.flatMap((paragraph, index) =>
    blocksOf(paragraph).map((block, at) => {
      const key = `${index}-${at}`;
      if (block.kind === "list") {
        const List = block.ordered ? "ol" : "ul";
        return (
          <List key={key} {...(block.ordered && block.start !== 1 ? { start: block.start } : {})}>
            {block.items.map((item, itemIndex) => (
              <li key={itemIndex}>{item}</li>
            ))}
          </List>
        );
      }
      if (block.kind === "code") return <pre key={key}>{block.lines.join("\n")}</pre>;
      return <p key={key}>{block.lines.join(" ")}</p>;
    }),
  );
  return (
    <div className={className} ref={ref}>
      {nodes}
    </div>
  );
}
