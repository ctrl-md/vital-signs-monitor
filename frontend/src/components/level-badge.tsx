import { LEVELS } from "@/lib/format";
import type { Level } from "@/lib/types";

/** The word is always shown, so the level never depends on colour alone. */
export function LevelBadge({ level, score }: { level: Level; score?: number }) {
  const meta = LEVELS[level];
  return (
    <span
      className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-semibold ring-1 ring-inset ${meta.badge}`}
    >
      {score !== undefined ? <span>NEWS2 {score}</span> : null}
      <span>{meta.label}</span>
    </span>
  );
}
