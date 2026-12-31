// The repositories' own pictures, kept on the phone. Each is looked for when
// its tile first shows, and again after a month.
import { ref, type Ref } from 'vue';
import { about } from './asking.ts';
import { one, write } from './db.ts';
import { forgeOf } from './forges.ts';
import { foldersIn, pictureIn, typeOf } from './kind.ts';
import { online, repos, tokenOf } from './state.ts';

interface Kept { at: number; src: string } // src '': it has none
const MONTH = 30 * 86_400_000;
const BIG = 100_000; // letters of base64: a picture this small is a few of them
const known = new Map<string, Ref<string>>();

export function pictureOf(repo: string): Ref<string> {
  let src = known.get(repo);
  if (!src) {
    known.set(repo, (src = ref('')));
    void show(repo, src);
  }
  return src;
}
async function show(repo: string, src: Ref<string>): Promise<void> {
  const had = await one<Kept>('kv', `picture ${repo}`).catch(() => undefined);
  src.value = had?.src ?? '';
  if (had && Date.now() - had.at < MONTH) return;
  line.push({ repo, src });
  while (going < 2 && line.length) void next();
}
// two at a time, beside the reading: a list of hundreds does not ask at once
const line: { repo: string; src: Ref<string> }[] = [];
let going = 0;
async function next(): Promise<void> {
  const { repo, src } = line.shift()!;
  going++;
  try {
    if (!online.value || !repos.value.has(repo)) known.delete(repo);
    else {
      src.value = await find(repo);
      await write([{ store: 'kv', key: `picture ${repo}`, value: { at: Date.now(), src: src.value } }]);
    }
  } catch {
    known.delete(repo); // no answer: the next time it shows
  }
  going--;
  if (line.length) void next();
}

async function find(repo: string): Promise<string> {
  const forge = forgeOf(repo);
  const token = await tokenOf(repo);
  // a token without the right to read the code: it keeps the icon of its kind
  const list = (path: string): Promise<string[]> => forge.folder(token, repo, path).catch((e: unknown) => {
    if (about(e)) return [] as string[];
    throw e;
  });
  const top = await list('');
  const at = async (folder: string, names: string[]) => {
    const file = pictureIn(names);
    if (!file) return '';
    const data = (await forge.file(token, repo, folder + file)).replace(/\s/g, '');
    return data && data.length <= BIG ? `data:${typeOf(file)};base64,${data}` : '';
  };
  const own = await at('', top);
  if (own) return own;
  for (const f of foldersIn(top)) {
    const names = await list(f);
    const src = await at(`${f}/`, names) || (names.includes('public') && (await at(`${f}/public/`, await list(`${f}/public`))));
    if (src) return src;
  }
  return '';
}
