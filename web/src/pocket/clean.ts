// The HTML of a text that anyone can write. This page holds a token, so what is
// not in the list goes, and its words stay. The page's CSP runs no script of it
// either.
import { hostOf } from './forges.ts';

const TAGS = new Set('A B BLOCKQUOTE BR CODE DD DEL DETAILS DIV DL DT EM H1 H2 H3 H4 H5 H6 HR I IMG INPUT KBD LI OL P PRE S SPAN STRONG SUB SUMMARY SUP TABLE TBODY TD TH THEAD TR UL'.split(' '));
const DROP = new Set('SCRIPT STYLE IFRAME OBJECT EMBED TEMPLATE FORM SVG MATH LINK META BASE NOSCRIPT TEXTAREA SELECT BUTTON'.split(' '));

export function clean(html: string, repo: string): string {
  const home = `https://${hostOf(repo)}`;
  const doc = new DOMParser().parseFromString(html, 'text/html'); // nothing in it runs or loads
  const walk = (el: Element) => {
    for (const c of [...el.children]) {
      if (DROP.has(c.tagName.toUpperCase())) {
        c.remove();
        continue;
      }
      walk(c);
      if (!TAGS.has(c.tagName) || (c.tagName === 'INPUT' && c.getAttribute('type') !== 'checkbox')) {
        c.replaceWith(...c.childNodes);
        continue;
      }
      const keep: Record<string, string> = {};
      const link = (v: string | null) => (v && /^https:\/\//i.test(v) ? v : v?.startsWith('/') && !v.startsWith('//') ? home + v : undefined);
      if (c.tagName === 'A') {
        const href = link(c.getAttribute('href'));
        if (href) Object.assign(keep, { href, target: '_blank', rel: 'noopener noreferrer' });
      }
      if (c.tagName === 'IMG') {
        const src = link(c.getAttribute('src'));
        if (src) Object.assign(keep, { src, alt: c.getAttribute('alt') ?? '', loading: 'lazy' });
      }
      if (c.tagName === 'INPUT') Object.assign(keep, { type: 'checkbox', disabled: '', ...(c.hasAttribute('checked') ? { checked: '' } : {}) });
      for (const a of [...c.attributes]) c.removeAttribute(a.name);
      for (const [k, v] of Object.entries(keep)) c.setAttribute(k, v);
    }
  };
  walk(doc.body);
  return doc.body.innerHTML;
}
