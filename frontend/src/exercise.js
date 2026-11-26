// Date + type helpers for the Exercise section. Everything here works in the user's LOCAL
// calendar: never go through toISOString(), which converts to UTC and can shift the day.

export const TYPES = [
  { id: 'weight_training', label: 'Weight training', lower: 'weight training' },
  { id: 'swimming', label: 'Swimming', lower: 'swimming' },
];

export const typeLower = (id) => TYPES.find((t) => t.id === id)?.lower ?? id;

const pad = (n) => String(n).padStart(2, '0');

/** Date -> "YYYY-MM-DD" from local fields. */
export const localISO = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;

/** "YYYY-MM-DD" -> local Date at midnight. */
export function parseISO(s) {
  const [y, m, d] = s.split('-').map(Number);
  return new Date(y, m - 1, d);
}

/** { y, m } (m is 0-11) -> "YYYY-MM" */
export const monthKey = ({ y, m }) => `${y}-${pad(m + 1)}`;

export const shiftMonth = ({ y, m }, delta) => {
  const d = new Date(y, m + delta, 1);
  return { y: d.getFullYear(), m: d.getMonth() };
};

export const sameMonth = (a, b) => a.y === b.y && a.m === b.m;

/**
 * Six Monday-first weeks for a month, always six rows so the grid height never changes.
 * Each cell is null (blank) or { date: "YYYY-MM-DD", day: number }.
 */
export function buildWeeks({ y, m }) {
  const first = new Date(y, m, 1);
  const lead = (first.getDay() + 6) % 7; // Monday = 0
  const days = new Date(y, m + 1, 0).getDate();
  const cells = [];
  for (let i = 0; i < lead; i++) cells.push(null);
  for (let d = 1; d <= days; d++) cells.push({ date: localISO(new Date(y, m, d)), day: d });
  while (cells.length < 42) cells.push(null);
  const weeks = [];
  for (let i = 0; i < 42; i += 7) weeks.push(cells.slice(i, i + 7));
  return weeks;
}

const longDate = new Intl.DateTimeFormat('en-US', { weekday: 'long', month: 'long', day: 'numeric', year: 'numeric' });
const monthYear = new Intl.DateTimeFormat('en-US', { month: 'long', year: 'numeric' });
const monthDay = new Intl.DateTimeFormat('en-US', { month: 'long', day: 'numeric' });

export const formatLong = (iso) => longDate.format(parseISO(iso)); // Tuesday, November 24, 2026
export const formatMonth = ({ y, m }) => monthYear.format(new Date(y, m, 1)); // November 2026
export const formatMonthDay = (iso) => monthDay.format(parseISO(iso)); // November 24

/** Distinct types present in a list of sessions, in stable order. */
export const typesOf = (list) => TYPES.filter((t) => list.some((s) => s.type === t.id)).map((t) => t.id);
