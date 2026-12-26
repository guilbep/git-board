// Opening an issue by a name: the command palette, an address in a text and
// #/open?name= do it the same way.
import type { Router } from 'vue-router';

// isName says a typed text is an address or a page's link, not a filter:
// the server reads it (GET /api/issues/find). Any other URL is a text to
// look for.
export const isName = (s: string): boolean =>
  /^https?:\/\/\S+(\/(issues|work_items|pull|merge_requests)\/\d+([/?#]\S*)?|#git-board-[0-9a-f]{40})$/i.test(s) || /^[^\s/]+\/\S*(#[\w-]+|!\d+)$/.test(s) && !s.includes('://');

// showIssue opens it over the board, in the panel, else on its page. A note
// (the link's id was another one) needs the page: it says it.
export function showIssue(router: Router, id: string, note?: string) {
  const at = router.currentRoute.value;
  if (at.path === '/' && !note) void router.replace({ query: { ...at.query, issue: id } });
  else void router.push({ path: `/issues/${id}`, ...(note ? { state: { note } } : {}) });
}

// openHref is the page that opens an issue by any name, whole: safeHref
// takes no other.
export const openHref = (name: string): string => `${location.origin}${location.pathname}#/open?name=${encodeURIComponent(name)}`;
