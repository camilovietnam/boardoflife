// Helpers for the Mindfulness section. Calendar/date helpers are shared with Exercise
// (see exercise.js); this file only adds what is specific to positive/negative events.

/** The fixed icon set the backend accepts, with accessible names. */
export const ICONS = [
  { key: 'lotus', label: 'Lotus' },
  { key: 'phone_off', label: 'Phone off' },
  { key: 'mountain', label: 'Mountain' },
  { key: 'people', label: 'People' },
  { key: 'flame', label: 'Flame' },
  { key: 'heart', label: 'Heart' },
  { key: 'sun', label: 'Sun' },
  { key: 'moon', label: 'Moon' },
  { key: 'leaf', label: 'Leaf' },
  { key: 'water', label: 'Water drop' },
  { key: 'music', label: 'Music' },
  { key: 'cloud', label: 'Cloud' },
];

export const KINDS = [
  { id: 'positive', label: 'Positive', group: 'Lifts you up' },
  { id: 'negative', label: 'Negative', group: 'Weighs you down' },
];

export const kindLabel = (k) => (k === 'negative' ? 'Negative' : 'Positive');

const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
export const sessionsText = (n) => plural(n, 'session', 'sessions');

/** Counts for a list of sessions (one day or one month). */
export function tally(list) {
  let pos = 0;
  let neg = 0;
  for (const s of list) {
    if (s.kind === 'negative') neg += 1;
    else pos += 1;
  }
  return { pos, neg, net: pos - neg };
}

/** Distinct types in order of first appearance: [{ type_id, icon, kind, name, n }] */
export function distinctTypes(list) {
  const map = new Map();
  for (const s of list) {
    const e = map.get(s.type_id);
    if (e) e.n += 1;
    else map.set(s.type_id, { type_id: s.type_id, icon: s.icon, kind: s.kind, name: s.type_name, n: 1 });
  }
  return [...map.values()];
}

/** Spoken description of a day's events. */
export function dayEvents(list) {
  const { pos, neg } = tally(list);
  if (!list.length) return 'no events';
  const parts = [];
  if (pos) parts.push(plural(pos, 'positive event', 'positive events'));
  if (neg) parts.push(plural(neg, 'negative event', 'negative events'));
  return `${parts.join(', ')}: ${list.map((s) => s.type_name).join(', ')}`;
}

/**
 * Visual class for a day: 'none' | 'p1'..'p4' (net positive) | 'bal' (equal, mixed) |
 * 'n1' | 'n2' (net negative). The negative cues (dashed border, minus chip) are added
 * separately whenever neg > 0, so color is never the only signal.
 */
export function tone({ pos, neg, net }) {
  if (pos + neg === 0) return 'none';
  if (net > 0) return `p${Math.min(4, net)}`;
  if (net === 0) return 'bal';
  return net === -1 ? 'n1' : 'n2';
}
