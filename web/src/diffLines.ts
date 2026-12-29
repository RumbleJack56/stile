import { Comment, DiffLine, Hunk, SessionDetail, Side, UNCOMMITTED } from "./api";

const maxQuoteCharacters = 200;

function quoteOf(line: DiffLine): string {
  const text = `${line.kind === "add" ? "+" : line.kind === "remove" ? "-" : " "} ${line.text}`;
  const characters = [...text];
  return characters.length > maxQuoteCharacters ? `${characters.slice(0, maxQuoteCharacters).join("")}…` : text;
}

export function anchorOf(line: DiffLine): { line: number; side: Side } {
  return line.kind === "remove" ? { line: line.old ?? 0, side: "old" } : { line: line.new ?? 0, side: "new" };
}

export function sitsOn(comment: Comment, line: DiffLine): boolean {
  const anchor = anchorOf(line);
  return comment.line > 0 && comment.line === anchor.line && comment.side === anchor.side && comment.quote === quoteOf(line);
}

export const recommendedCommitLines = 250;

export function fileName(file: string): string {
  return file.slice(file.lastIndexOf("/") + 1);
}

export function splitPath(file: string): { dir: string; name: string } {
  const name = fileName(file);
  return { dir: file.slice(0, file.length - name.length), name };
}

export function groupByFile(hunks: Hunk[]): { file: string; hunks: Hunk[] }[] {
  const files: { file: string; hunks: Hunk[] }[] = [];
  for (const hunk of hunks) {
    const last = files.at(-1);
    if (last && last.file === hunk.file) {
      last.hunks.push(hunk);
    } else {
      files.push({ file: hunk.file, hunks: [hunk] });
    }
  }
  return files;
}

export function plural(count: number, word: string): string {
  return `${count} ${word}${count === 1 ? "" : "s"}`;
}

export function rangeLabel(hunk: Pick<Hunk, "old_start" | "old_count" | "new_start" | "new_count">): string {
  const [label, start, count] = hunk.new_count > 0 ? ["line", hunk.new_start, hunk.new_count] : ["removed line", hunk.old_start, hunk.old_count];
  return count === 1 ? `${label} ${start}` : `${label}s ${start}–${start + count - 1}`;
}

export function capitalize(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1);
}

export function viewLabel(session: SessionDetail): string {
  if (session.selected === UNCOMMITTED) return "Uncommitted changes";
  if (session.commit) return `Commit ${session.commit.id.slice(0, 7)}`;
  return "No commits yet";
}
