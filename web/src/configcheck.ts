// The file editor's check of a text (Settings › The file): TOML first,
// here, with its line and column; then what the server refused of it (PUT
// /api/config?dry_run=1), its message; else what it holds. Pure: node runs
// configcheck.test.ts on it.
import { parse } from 'smol-toml';

export interface ConfigCheck {
  ok: boolean;
  error?: { line: number; col: number; message: string };
  message?: string;
  warnings: string[];
  summary: { fields: string[]; views: string[]; sprints: number };
}

const keys = (v: unknown) => (v && typeof v === 'object' && !Array.isArray(v) ? Object.keys(v) : []);

export function checkOf(text: string, refused: string): ConfigCheck {
  const empty = { fields: [], views: [], sprints: 0 };
  let doc: Record<string, unknown>;
  try {
    doc = parse(text) as Record<string, unknown>;
  } catch (e) {
    const err = e as { line?: number; column?: number; message?: string };
    const first = (err.message ?? String(e)).split('\n')[0]!.replace(/^Invalid TOML document: /, '');
    return { ok: false, error: { line: err.line ?? 1, col: err.column ?? 1, message: first }, warnings: [], summary: empty };
  }
  if (refused) return { ok: false, message: refused, warnings: [], summary: empty };
  const sprints = (doc.sprints as { list?: unknown[] } | undefined)?.list;
  return { ok: true, warnings: signoffWarnings(doc), summary: { fields: keys(doc.fields), views: keys(doc.views), sprints: Array.isArray(sprints) ? sprints.length : 0 } };
}

// the validation statuses: [cycle] validation, else those the status
// options' words name, the last option aside (domain/cycle's validation)
const validationWords = ['validation', 'qa', 'uat', 'acceptance', 'test', 'tests', 'metier', 'verify', 'staging'];
export function validationOf(cycle: Record<string, unknown>, options: string[]): string[] {
  if (Array.isArray(cycle.validation)) return cycle.validation.map(String);
  return options.slice(0, -1).filter((o) => o.toLowerCase().split(/[-_ ]/).some((w) => validationWords.includes(w)));
}

// signoffWarnings: a [cycle.signoffs] key no validation status names
// counts as verify (domain/cycle Config.Warnings, the same words)
function signoffWarnings(doc: Record<string, unknown>): string[] {
  const cycle = doc.cycle as Record<string, unknown> | undefined;
  const keys = Object.keys((cycle?.signoffs as Record<string, unknown> | undefined) ?? {}).sort();
  if (!cycle || !keys.length) return [];
  const status = (doc.fields as Record<string, { options?: unknown }> | undefined)?.status;
  const v = validationOf(cycle, Array.isArray(status?.options) ? status.options.map(String) : []);
  return keys.filter((k) => !v.includes(k)).map((k) => `sign-off "${k}" is named by no status: it counts as verify, and anyone can sign it off`);
}
