<script>
  import { tick } from 'svelte';
  import ExerciseGlyph from './ExerciseGlyph.svelte';
  import { buildWeeks, formatLong, typeLower, typesOf, parseISO } from '../exercise.js';

  // Month grid, Monday first. One real <button> per day inside an ARIA grid with a roving
  // tabindex (Tab enters the grid once; arrow keys move between days).
  let { view, items = [], loading = false, today, celebrate = null, batch = 0, onpick, ondone } = $props();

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
    const n = list.length;
    let text = formatLong(cell.date);
    if (cell.date === today) text = `Today, ${text}`;
    if (n === 0) text += ': no sessions';
    else text += `: ${n} ${n === 1 ? 'session' : 'sessions'}: ${list.map((s) => typeLower(s.type)).join(', ')}`;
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

<div class="cal" role="grid" aria-labelledby="exercise-month-title" aria-busy={loading} bind:this={gridEl}>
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
                {@const n = list.length}
                {@const future = cell.date > today}
                <button
                  type="button"
                  class="day l{Math.min(4, n)}"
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
                  onanimationend={(e) => e.animationName === 'stamp' && ondone?.()}
                >
                  <span class="num" aria-hidden="true">{cell.day}</span>
                  {#if cell.date === today}<span class="mark" aria-hidden="true"></span>{/if}
                  {#if n >= 2}<span class="count" aria-hidden="true">×{n}</span>{/if}
                  {#if n > 0}
                    <span class="glyphs" aria-hidden="true">
                      {#each typesOf(list) as t (t)}<ExerciseGlyph type={t} size={17} />{/each}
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
    position: relative; display: block; width: 100%; height: 100%; box-sizing: border-box; padding: 0.35rem 0.4rem;
    font: inherit; text-align: left; cursor: pointer; border-radius: 6px; border: 1px solid #8a8aa0;
    color: var(--space-indigo); background: #fff;
    transition: transform 140ms ease, box-shadow 140ms ease;
  }
  .day:hover:not(.future) { transform: translateY(-2px); box-shadow: 0 3px 0 rgba(59, 59, 88, 0.3); border-color: var(--space-indigo); }
  .num { font-size: 0.85rem; font-weight: 700; font-variant-numeric: tabular-nums; line-height: 1; }

  /* Intensity scale: 0, 1, 2, 3, 4+ sessions. Text/glyph colors are paired for contrast. */
  .l1 { background: #ead9eb; }
  .l2 { background: #c9a0ca; }
  .l3 { background: #783d78; color: #fff; border-color: #783d78; }
  .l4 { background: #3b3b58; color: #fff; border-color: #3b3b58; }

  .glyphs { position: absolute; right: 0.35rem; bottom: 0.3rem; display: inline-flex; gap: 0.15rem; }
  .count {
    position: absolute; right: 0.3rem; top: 0.3rem; padding: 0.05rem 0.35rem; font-size: 0.68rem; font-weight: 700;
    font-variant-numeric: tabular-nums; line-height: 1.2; border-radius: 999px; color: #fff; background: var(--space-indigo);
  }
  .l3 .count, .l4 .count { color: var(--space-indigo); background: #fff; }

  /* Today: a ring that sits outside the square, plus a diamond: shape, not just color. */
  .today { box-shadow: 0 0 0 2px #fff, 0 0 0 4px var(--space-indigo); }
  .today:hover:not(.future) { box-shadow: 0 0 0 2px #fff, 0 0 0 4px var(--space-indigo); }
  .mark { position: absolute; left: 0.45rem; bottom: 0.45rem; width: 7px; height: 7px; background: currentColor; transform: rotate(45deg); }

  /* Future days: dashed, flat, inert. */
  .future { cursor: not-allowed; border-style: dashed; background: #f6f5f8; color: #6b6b80; }

  .skel { background: #e6e2ec; border-color: transparent; animation: breathe 1.4s ease-in-out infinite; }

  .pop { animation: stamp 700ms cubic-bezier(0.2, 0.8, 0.2, 1); }
  .pop::after {
    content: ''; position: absolute; inset: -2px; border-radius: 8px; border: 3px solid var(--amethyst-smoke);
    pointer-events: none; animation: ring 700ms ease-out forwards;
  }
  @keyframes reveal { from { opacity: 0; transform: translateY(8px) scale(0.92); } to { opacity: 1; transform: none; } }
  @keyframes breathe { 50% { opacity: 0.5; } }
  @keyframes stamp { 0% { transform: scale(0.7); } 45% { transform: scale(1.18) rotate(-2deg); } 100% { transform: scale(1); } }
  @keyframes ring { from { opacity: 1; transform: scale(1); } to { opacity: 0; transform: scale(1.55); } }

  @media (max-width: 520px) {
    .cal, .row { gap: 3px; }
    .day { padding: 0.25rem; }
    .glyphs { right: 0.2rem; bottom: 0.2rem; }
    .glyphs :global(svg) { width: 13px; height: 13px; }
    .count { font-size: 0.6rem; padding: 0 0.25rem; right: 0.15rem; top: 0.15rem; }
    .mark { left: 0.3rem; bottom: 0.3rem; }
  }
  @media (prefers-reduced-motion: reduce) {
    .slot, .skel, .pop { animation: none; transition: none; }
    .pop::after { display: none; }
    .day { transition: none; }
    .day:hover:not(.future) { transform: none; }
  }
</style>
