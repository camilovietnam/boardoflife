<script>
  import { tick } from 'svelte';
  import MindfulnessGlyph from './MindfulnessGlyph.svelte';
  import { buildWeeks, formatLong, parseISO } from '../exercise.js';
  import { tally, tone, distinctTypes, dayEvents } from '../mindfulness.js';

  // Month grid, Monday first, always six rows. One real <button> per day inside an ARIA grid
  // with a roving tabindex (Tab enters the grid once; arrow keys move between days).
  // Tint = the day's net balance. Negative events are also marked by a dashed border and a
  // notched "−N" chip, so color is never the only signal.
  let { view, items = [], loading = false, today, celebrate = null, batch = 0, onpick, ondone } = $props();

  const MAX_GLYPHS = 3;
  const WEEKDAYS = [
    ['Mon', 'Monday'], ['Tue', 'Tuesday'], ['Wed', 'Wednesday'], ['Thu', 'Thursday'],
    ['Fri', 'Friday'], ['Sat', 'Saturday'], ['Sun', 'Sunday'],
  ];

  const weeks = $derived(buildWeeks(view));
  const dates = $derived(weeks.flat().filter(Boolean).map((c) => c.date));
  const byDate = $derived.by(() => {
    const map = new Map();
    for (const s of items) {
      if (!map.has(s.date)) map.set(s.date, []);
      map.get(s.date).push(s);
    }
    return map;
  });

  let focusDate = $state(null);
  const tabbable = $derived(
    focusDate && dates.includes(focusDate) ? focusDate : dates.includes(today) ? today : dates[0],
  );

  let gridEl;

  function label(cell) {
    const list = byDate.get(cell.date) ?? [];
    let text = formatLong(cell.date);
    if (cell.date === today) text = `Today, ${text}`;
    text += `: ${dayEvents(list)}`;
    if (cell.date > today) text += '. Not available yet, this day is in the future';
    return text;
  }

  async function move(date) {
    focusDate = date;
    await tick();
    gridEl?.querySelector(`[data-date="${date}"]`)?.focus();
  }

  function step(date, days) {
    const d = parseISO(date);
    d.setDate(d.getDate() + days);
    const y = d.getFullYear();
    const iso = `${y}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
    return dates.includes(iso) ? iso : null;
  }

  function onkeydown(event, cell) {
    const deltas = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7 };
    let target = null;
    if (event.key in deltas) target = step(cell.date, deltas[event.key]);
    else if (event.key === 'Home') target = dates[0];
    else if (event.key === 'End') target = dates[dates.length - 1];
    else return;
    event.preventDefault();
    if (target) move(target);
  }

  function activate(cell, event) {
    if (cell.date > today) return; // aria-disabled: focusable but inert
    onpick(cell.date, event.currentTarget);
  }
</script>

<div class="cal" role="grid" aria-labelledby="mindfulness-month-title" aria-busy={loading} bind:this={gridEl}>
  <div class="row head" role="row">
    {#each WEEKDAYS as [short, full]}
      <span class="wd" role="columnheader" aria-label={full}><span aria-hidden="true">{short}</span></span>
    {/each}
  </div>

  {#key batch}
    {#each weeks as week, w}
      {#if week.every((c) => c === null)}
        <div class="row" aria-hidden="true">
          {#each week as _}<span class="blank"></span>{/each}
        </div>
      {:else}
        <div class="row" role="row">
          {#each week as cell, i}
            <div role="gridcell" class="slot" style="--d: {(w * 7 + i) * 12}ms">
              {#if cell === null}
                <span class="blank"></span>
              {:else if loading}
                <span class="day skel" aria-hidden="true"></span>
              {:else}
                {@const list = byDate.get(cell.date) ?? []}
                {@const t = tally(list)}
                {@const future = cell.date > today}
                {@const kinds = distinctTypes(list)}
                <button
                  type="button"
                  class="day {tone(t)}"
                  class:hasneg={t.neg > 0}
                  class:today={cell.date === today}
                  class:future
                  class:pop={celebrate?.date === cell.date}
                  data-date={cell.date}
                  tabindex={cell.date === tabbable ? 0 : -1}
                  aria-label={label(cell)}
                  aria-current={cell.date === today ? 'date' : undefined}
                  aria-disabled={future ? 'true' : undefined}
                  onclick={(e) => activate(cell, e)}
                  onkeydown={(e) => onkeydown(e, cell)}
                  onfocus={() => (focusDate = cell.date)}
                  onanimationend={(e) => e.animationName.includes('stamp') && ondone?.()}
                >
                  <span class="num" aria-hidden="true">{cell.day}</span>
                  {#if cell.date === today}<span class="mark" aria-hidden="true"></span>{/if}
                  {#if t.pos + t.neg > 0}
                    <span class="chips" aria-hidden="true">
                      {#if t.pos}<span class="chip pos">+{t.pos}</span>{/if}
                      {#if t.neg}<span class="chip neg">−{t.neg}</span>{/if}
                    </span>
                    <span class="glyphs" aria-hidden="true">
                      {#each kinds.slice(0, MAX_GLYPHS) as k (k.type_id)}
                        <span class="g" class:ng={k.kind === 'negative'}><MindfulnessGlyph icon={k.icon} size={15} /></span>
                      {/each}
                      {#if kinds.length > MAX_GLYPHS}<span class="more">+{kinds.length - MAX_GLYPHS}</span>{/if}
                    </span>
                  {/if}
                </button>
              {/if}
            </div>
          {/each}
        </div>
      {/if}
    {/each}
  {/key}
</div>

<style>
  .cal { display: flex; flex-direction: column; gap: 6px; width: 100%; }
  .row { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); gap: 6px; }
  .wd { padding: 0 0 0.25rem; text-align: center; font-size: 0.72rem; font-weight: 700; letter-spacing: 0.12em; text-transform: uppercase; color: #4a4a5c; }
  .slot, .blank { display: block; aspect-ratio: 1; min-width: 0; }
  .slot { animation: reveal 420ms cubic-bezier(0.2, 0.8, 0.2, 1) backwards; animation-delay: var(--d); }

  .day {
    position: relative; display: block; width: 100%; height: 100%; box-sizing: border-box; padding: 0.3rem 0.35rem;
    font: inherit; text-align: left; cursor: pointer; border-radius: 6px; border: 1px solid #8a8aa0;
    color: var(--space-indigo); background: #fff; overflow: hidden;
    transition: transform 140ms ease, box-shadow 140ms ease;
  }
  .day:hover:not(.future) { transform: translateY(-2px); box-shadow: 0 3px 0 rgba(59, 59, 88, 0.3); border-color: var(--space-indigo); }
  .num { font-size: 0.85rem; font-weight: 700; font-variant-numeric: tabular-nums; line-height: 1; }

  /* Net-positive: calm sage steps. */
  .p1 { background: #e1f1e9; }
  .p2 { background: #b5dcc9; }
  .p3 { background: #1d6b57; color: #fff; border-color: #1d6b57; }
  .p4 { background: #0f4a3c; color: #fff; border-color: #0f4a3c; }
  /* Balanced (same number of both kinds): a quiet neutral. */
  .bal { background: #eceaf1; }
  /* Net-negative: warm clay steps (semantic family, separate from the brand palette). */
  .n1 { background: #fde8d9; color: #5c1f02; }
  .n2 { background: #f6c9a8; color: #4a1700; }
  /* Any negative event: dashed warm border. Shape, not just hue. */
  .hasneg { border: 2px dashed #9a3412; padding: calc(0.3rem - 1px) calc(0.35rem - 1px); }
  .hasneg:hover:not(.future) { border-color: #9a3412; }
  /* On the dark sage steps the clay dashes would vanish: use a light clay there. */
  .p3.hasneg, .p4.hasneg, .p3.hasneg:hover:not(.future), .p4.hasneg:hover:not(.future) { border-color: #fdd9c2; }

  .chips { position: absolute; top: 0.25rem; right: 0.25rem; display: flex; flex-direction: column; align-items: flex-end; gap: 2px; }
  .chip { padding: 0 0.32rem; font-size: 0.66rem; font-weight: 700; line-height: 1.3; font-variant-numeric: tabular-nums; color: #fff; border: 1px solid #fff; }
  .chip.pos { background: #1d6b57; border-radius: 999px; }
  /* Notched corners: a different silhouette from the round positive chip. */
  .chip.neg { background: #9a3412; border-radius: 0; clip-path: polygon(0 3px, 3px 0, 100% 0, 100% calc(100% - 3px), calc(100% - 3px) 100%, 0 100%); padding: 0 0.38rem; }
  .p3 .chip.pos, .p4 .chip.pos { background: #fff; color: #0f4a3c; }

  .glyphs { position: absolute; left: 0.3rem; right: 0.3rem; bottom: 0.28rem; display: flex; align-items: center; gap: 0.15rem; }
  .g { display: inline-flex; padding: 1px; }
  /* Negative glyphs sit in a dashed box; positive ones stand free. */
  .g.ng { border: 1.5px dashed currentColor; }
  .more { font-size: 0.66rem; font-weight: 700; font-variant-numeric: tabular-nums; }

  .today { box-shadow: 0 0 0 2px #fff, 0 0 0 4px var(--space-indigo); }
  .today:hover:not(.future) { box-shadow: 0 0 0 2px #fff, 0 0 0 4px var(--space-indigo); }
  .mark { position: absolute; left: 0.45rem; top: 1.45rem; width: 7px; height: 7px; background: currentColor; transform: rotate(45deg); }

  .future { cursor: not-allowed; border-style: dashed; background: #f6f5f8; color: #6b6b80; }
  .skel { background: #e6e2ec; border-color: transparent; animation: breathe 1.4s ease-in-out infinite; }

  .pop { animation: stamp 700ms cubic-bezier(0.2, 0.8, 0.2, 1); }
  .pop::after { content: ''; position: absolute; inset: -2px; border-radius: 8px; border: 3px solid var(--space-indigo); pointer-events: none; animation: ring 700ms ease-out forwards; }
  @keyframes reveal { from { opacity: 0; transform: translateY(8px) scale(0.92); } to { opacity: 1; transform: none; } }
  @keyframes breathe { 50% { opacity: 0.5; } }
  @keyframes stamp { 0% { transform: scale(0.7); } 45% { transform: scale(1.18) rotate(-2deg); } 100% { transform: scale(1); } }
  @keyframes ring { from { opacity: 1; transform: scale(1); } to { opacity: 0; transform: scale(1.55); } }

  @media (max-width: 520px) {
    .cal, .row { gap: 3px; }
    .day { padding: 0.2rem; }
    .glyphs { left: 0.2rem; bottom: 0.2rem; }
    .glyphs :global(svg) { width: 11px; height: 11px; }
    .chip { font-size: 0.58rem; padding: 0 0.2rem; }
    .chips { top: 0.15rem; right: 0.15rem; }
    .mark { left: 0.3rem; top: 1.2rem; }
  }
  @media (prefers-reduced-motion: reduce) {
    .slot, .skel, .pop { animation: none; transition: none; }
    .pop::after { display: none; }
    .day { transition: none; }
    .day:hover:not(.future) { transform: none; }
  }
</style>
