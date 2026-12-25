import { useNavigate, useRouter, useRouterState } from "@tanstack/react-router";
import { useEffect, useRef, useState } from "react";
import { announce, toast } from "./Announcer";
import { CommitSummary, SessionDetail, setAccepted, UNCOMMITTED } from "./api";
import { failureText, isOpen, Placed } from "./Comments";
import { fileName, plural } from "./diffLines";
import { runShortcut, Shortcut } from "./keys";
import { ActionId, useBindings } from "./keymap";
import { commitIn, useWalk } from "./steps";
import { subtaskNumber } from "./subtasks";

const confirmAcceptMs = 4000;
const reloadsAtMost = 3;

type Change = { id: string; file: string; accepted: boolean };

type Arrival = { commit: string; id?: string; direction: 1 | -1; lead: string; takeBack?: boolean };

type Decided = { commit: string; id: string };

export function useQueue(projectId: string, session: SessionDetail, walk: ReturnType<typeof useWalk>, placed: Map<string, Placed[]>) {
  const { selected, hunks, file_changes: fileChanges } = session;
  const { walkRef, unseen, counts, stepping, jumpToHunk, subtaskIsLoading } = walk;
  const router = useRouter();
  const navigate = useNavigate();
  const binding = useBindings();
  const ready = useRouterState({ select: (state) => commitIn(state.location) === commitIn(state.resolvedLocation) });
  const marks = useRef(new Map<string, boolean>());
  const [, setMarked] = useState(0);
  const saves = useRef(Promise.resolve());
  const unsaved = useRef(0);
  const failed = useRef(false);
  const history = useRef<Decided[]>([]);
  const arrival = useRef<Arrival | null>(null);
  const kept = useRef<ActionId[]>([]);
  const playing = useRef(false);
  const gone = useRef(false);
  const confirm = useRef<{ hunk: string; until: number } | null>(null);
  const dismissWarning = useRef(() => {});
  const latest = useRef({ land, settle, outdated });
  latest.current = { land, settle, outdated };

  const items: Change[] = selected === UNCOMMITTED ? [] : [...hunks, ...fileChanges];

  function accepted(change: Change): boolean {
    return marks.current.get(`${selected} ${change.id}`) ?? change.accepted;
  }

  const open = (change: Change) => !accepted(change);
  const shown = <T extends Change>(change: T): T => ({ ...change, accepted: accepted(change) });
  const commits = session.commits.map((commit) => (commit.id === selected && items.length > 0 ? { ...commit, left: items.filter(open).length } : commit));
  const left = session.archived ? 0 : commits.reduce((sum, commit) => sum + (commit.left ?? 0), 0);

  function save(commit: string, id: string, value: boolean) {
    const key = `${commit} ${id}`;
    marks.current.set(key, value);
    setMarked((count) => count + 1);
    unsaved.current += 1;
    saves.current = saves.current.then(async () => {
      try {
        await setAccepted(projectId, session.id, { [commit]: [id] }, value);
      } catch (failure) {
        marks.current.delete(key);
        setMarked((count) => count + 1);
        history.current = history.current.filter((entry) => entry.commit !== commit || entry.id !== id);
        if (!failed.current) {
          failed.current = true;
          kept.current = [];
          arrive({ commit, id, direction: 1, lead: "Not saved. " });
          toast(`Not saved: ${failureText(failure)}`, confirmAcceptMs);
        }
      }
      unsaved.current -= 1;
      if (unsaved.current > 0) return;
      failed.current = false;
      reload(reloadsAtMost);
    });
  }

  function outdated(): boolean {
    return items.some((change) => accepted(change) !== change.accepted);
  }

  async function reload(times: number) {
    await router.invalidate();
    if (unsaved.current > 0 || gone.current) return;
    if (times > 1 && latest.current.outdated()) return reload(times - 1);
    marks.current.clear();
    setMarked((count) => count + 1);
  }

  function busy(): boolean {
    return arrival.current !== null || subtaskIsLoading();
  }

  function held(id: ActionId, run: () => void): Shortcut {
    return {
      id,
      run: () => {
        if (!playing.current && (busy() || kept.current.length > 0)) kept.current.push(id);
        else run();
      },
    };
  }

  function stillLoading(): boolean {
    if (!busy() && kept.current.length === 0) return false;
    toast("Still loading");
    return true;
  }

  function onCard(): string | undefined {
    return document.activeElement?.closest<HTMLElement>("[data-change]")?.dataset.change;
  }

  function offCard(run: () => void): () => void {
    return () => {
      if (onCard() && hunks.length > 0) jumpToHunk(position(true));
      else run();
    };
  }

  function position(ofHunk = false): number {
    const id = onCard();
    if (id && !ofHunk) return items.findIndex((change) => change.id === id);
    return walkRef.current && hunks.length > 0 ? Math.min(walkRef.current.hunk, hunks.length - 1) : -1;
  }

  function sayAllAccepted() {
    toast(`Everything is accepted. Press ${binding("go-overview")} for the overview`, confirmAcceptMs);
  }

  function seek(direction: 1 | -1, lead = "") {
    if (session.archived) {
      sayAllAccepted();
      return;
    }
    const from = position();
    const here = direction > 0 ? items.findIndex((change, index) => index > from && open(change)) : items.slice(0, Math.max(0, from)).map(open).lastIndexOf(true);
    if (here !== -1) {
      arrive({ commit: selected, id: items[here].id, direction, lead });
      return;
    }
    const oldestFirst = [...session.commits].reverse();
    const at = selected === UNCOMMITTED ? oldestFirst.length : oldestFirst.findIndex((commit) => commit.id === selected);
    const ahead = direction > 0 ? oldestFirst.slice(at + 1) : oldestFirst.slice(0, Math.max(0, at)).reverse();
    const unfinished = (commit: CommitSummary) => (commit.id === selected ? items.some(open) : Boolean(commit.left));
    let target = ahead.find(unfinished);
    let wrapped = "";
    if (!target) {
      target = (direction > 0 ? oldestFirst : oldestFirst.reverse()).find(unfinished);
      wrapped = direction > 0 ? "Back to the first one left. " : "On to the last one left. ";
    }
    if (target) arrive({ commit: target.id, direction, lead: lead + wrapped });
    else sayAllAccepted();
  }

  async function arrive(next: Arrival) {
    if (gone.current) return;
    arrival.current = next;
    if (latest.current.land() || commitIn(router.state.location) === next.commit) return;
    const number = subtaskNumber(session.commits, next.commit);
    if (number) next.lead += `Subtask ${number.number} of ${number.total}. `;
    await saves.current;
    if (arrival.current !== next) return;
    await navigate({ to: "/p/$projectId/s/$sessionId", params: { projectId, sessionId: session.id }, search: { commit: next.commit }, resetScroll: false, viewTransition: false });
  }

  function land(): boolean {
    const next = arrival.current;
    if (!next || next.commit !== selected || subtaskIsLoading()) return false;
    arrival.current = null;
    let index = next.id ? items.findIndex((change) => change.id === next.id) : next.direction > 0 ? items.findIndex(open) : items.map(open).lastIndexOf(true);
    if (index === -1) {
      if (!next.id) seek(next.direction, next.lead);
      return true;
    }
    const change = items[index];
    if (next.takeBack && accepted(change)) {
      save(selected, change.id, false);
      next.lead += "Taken back. ";
    }
    if (index < hunks.length) {
      jumpToHunk(index, next.lead);
      return true;
    }
    if (hunks.length > 0) jumpToHunk(hunks.length - 1);
    const element = document.querySelector<HTMLElement>(`[data-change="${CSS.escape(change.id)}"] button`);
    element?.focus();
    element?.scrollIntoView({ block: "nearest" });
    announce(`${next.lead}File change: ${change.file}`);
    return true;
  }

  function settle() {
    if (arrival.current && arrival.current.commit !== selected) arrival.current = null;
    land();
    while (kept.current.length > 0 && !busy()) {
      playing.current = true;
      runShortcut(kept.current.shift()!);
      playing.current = false;
    }
  }

  useEffect(() => {
    if (!ready) return;
    let frame = requestAnimationFrame(() => {
      frame = requestAnimationFrame(() => latest.current.settle());
    });
    return () => cancelAnimationFrame(frame);
  }, [ready, selected]);

  useEffect(() => {
    gone.current = false;
    return () => {
      gone.current = true;
      arrival.current = null;
    };
  }, []);

  function mayAccept(id: string): boolean {
    const comments = (placed.get(id) ?? []).filter(isOpen).length;
    const warned = confirm.current;
    if (comments > 0 && !(warned?.hunk === id && warned.until >= Date.now())) {
      confirm.current = { hunk: id, until: Date.now() + confirmAcceptMs };
      dismissWarning.current = toast(`This hunk has ${plural(comments, "open comment")}. Accept it again within ${confirmAcceptMs / 1000} seconds to accept anyway.`, confirmAcceptMs);
      return false;
    }
    confirm.current = null;
    dismissWarning.current();
    return true;
  }

  function nameOf(change: Change): string {
    const index = hunks.findIndex((hunk) => hunk.id === change.id);
    return index === -1 ? fileName(change.file) : `Hunk ${index + 1}`;
  }

  function toggle(change: Change) {
    if (selected === UNCOMMITTED) {
      announce("Only committed hunks can be accepted");
      return;
    }
    const was = accepted(change);
    if (!was && !mayAccept(change.id)) return;
    if (was) history.current = history.current.filter((entry) => entry.commit !== selected || entry.id !== change.id);
    save(selected, change.id, !was);
    announce(was ? `${nameOf(change)} is no longer accepted` : `${nameOf(change)} accepted`);
  }

  function accept() {
    if (stillLoading()) return;
    if (selected === UNCOMMITTED) {
      announce("Only committed hunks can be accepted");
      return;
    }
    const change = items[position()];
    if (!change) {
      announce(items.length > 0 ? `No hunks here. Press ${binding("undecided-next")} to reach a file change` : "No hunks to accept");
      return;
    }
    if (unseen.current === change.id) {
      unseen.current = undefined;
      dismissWarning.current = toast(`Code changed. Press ${binding("accept")} again to accept this hunk`, confirmAcceptMs);
      return;
    }
    const was = accepted(change);
    const at = walkRef.current;
    if (!was && stepping && at && hunks[at.hunk]?.id === change.id && at.step < counts[at.hunk]) {
      toast(`Press ${binding("hunk-next")} to see the rest of this hunk first`, confirmAcceptMs);
      return;
    }
    if (!was) {
      if (!mayAccept(change.id)) return;
      history.current.push({ commit: selected, id: change.id });
      save(selected, change.id, true);
    }
    seek(1, was ? "" : "Accepted. ");
  }

  function undo() {
    if (stillLoading()) return;
    const last = history.current.pop();
    if (last && !session.commits.some((commit) => commit.id === last.commit)) {
      toast("The agent rewrote the subtask you accepted last, so that accept is gone already", confirmAcceptMs);
      return;
    }
    if (last) {
      arrive({ ...last, direction: 1, lead: "", takeBack: true });
      return;
    }
    const change = items[position()];
    if (change && accepted(change)) arrive({ commit: selected, id: change.id, direction: 1, lead: "", takeBack: true });
    else announce("Nothing to take back");
  }

  const centre = walk.current?.hunk;
  useEffect(
    () => () => {
      confirm.current = null;
      dismissWarning.current();
    },
    [centre === undefined ? undefined : hunks[centre]?.id, selected],
  );

  return { shown, commits, left, held, seek, accept, undo, toggle, offCard };
}
