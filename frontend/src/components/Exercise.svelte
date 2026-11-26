<script>
  import { onMount, onDestroy, tick } from 'svelte';
  import { listExerciseSessions } from '../api.js';
  import ExerciseCalendar from './ExerciseCalendar.svelte';
  import ExerciseLogDialog from './ExerciseLogDialog.svelte';
  import ExerciseGlyph from './ExerciseGlyph.svelte';
  import HealthBar from './HealthBar.svelte';
  import {
    TYPES, localISO, monthKey, shiftMonth, sameMonth, formatMonth, formatMonthDay, typeLower,
  } from '../exercise.js';

  const now = new Date();
  let today = $state(localISO(now));
  let view = $state({ y: now.getFullYear(), m: now.getMonth() });
  let items = $state([]);
  let status = $state('loading'); // 'loading' | 'ready' | 'error'
  let batch = $state(0); // bump to replay the staggered reveal
  let announcement = $state('');
  let dialog = $state(null); // { date } while the log dialog is open
  let celebrate = $state(null);
  let logBtn;
  let healthbar;
  let trigger = null;
  let controller;
  let seq = 0;

  const thisMonth = $derived({ y: Number(today.slice(0, 4)), m: Number(today.slice(5, 7)) - 1 });
  const atCurrent = $derived(sameMonth(view, thisMonth));
  const title = $derived(formatMonth(view));

  const stats = $derived.by(() => {
    const per = Object.fromEntries(TYPES.map((t) => [t.id, 0]));
    for (const s of items) if (s.type in per) per[s.type] += 1;
    return { total: items.length, per, days: new Set(items.map((s) => s.date)).size };
  });

  async function load() {
    const mine = ++seq;
    controller?.abort();
    controller = new AbortController();
    status = 'loading';
    items = [];
    try {
      const res = await listExerciseSessions(monthKey(view), { signal: controller.signal });
      if (mine !== seq) return; // a newer month was requested
      items = Array.isArray(res?.items) ? res.items : [];
      status = 'ready';
      batch += 1;
      const n = items.length;
      announcement = `${title}: ${n === 0 ? 'no sessions' : `${n} ${n === 1 ? 'session' : 'sessions'}`} logged.`;
    } catch (err) {
      if (err?.name === 'AbortError' || mine !== seq) return;
      status = 'error';
    }
  }

  function go(next) {
    view = next;
    load();
  }

  const refreshToday = () => (today = localISO(new Date()));
  const onVisible = () => document.visibilityState === 'visible' && refreshToday();

  onMount(() => {
    document.addEventListener('visibilitychange', onVisible);
    load();
  });
  onDestroy(() => {
    seq += 1;
    controller?.abort();
    document.removeEventListener('visibilitychange', onVisible);
  });

  function openLog(date, el) {
    refreshToday();
    trigger = el ?? null;
    dialog = { date };
  }

  async function closeDialog() {
    dialog = null;
    await tick();
    (trigger?.isConnected ? trigger : logBtn)?.focus();
  }

  function logged(session) {
    healthbar?.refresh(); // the server already applied the health gain; silent in-place read
    // Update in place when the session belongs to the month on screen.
    if (session.date.slice(0, 7) === monthKey(view)) {
      items = [...items, session];
      celebrate = { date: session.date };
    }
    announcement = `Logged ${typeLower(session.type)} on ${formatMonthDay(session.date)}.`;
  }

  const monthShort = $derived(new Intl.DateTimeFormat('en-US', { month: 'long' }).format(new Date(view.y, view.m, 1)));
</script>

<section class="exercise" aria-labelledby="exercise-title">
  <header class="head">
    <div>
      <p class="eyebrow">Training log</p>
      <h1 id="exercise-title">Exercise</h1>
      <HealthBar bind:this={healthbar} section="exercise" label="Exercise" />
    </div>
    <button type="button" class="log" bind:this={logBtn} onclick={(e) => openLog(today, e.currentTarget)}>
      <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5v14M5 12h14" /></svg>
      Log today’s session
    </button>
  </header>

  <div class="toolbar">
    <h2 id="exercise-month-title">{title}</h2>
    <div class="nav" role="group" aria-label="Choose month">
      <button type="button" class="step" aria-label="Previous month" onclick={() => go(shiftMonth(view, -1))}>
        <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M15 6l-6 6 6 6" /></svg>
      </button>
      <button type="button" class="todaybtn" disabled={atCurrent} onclick={() => go(thisMonth)}>Today</button>
      <button type="button" class="step" aria-label="Next month" disabled={atCurrent} onclick={() => go(shiftMonth(view, 1))}>
        <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M9 6l6 6-6 6" /></svg>
      </button>
    </div>
  </div>

  <div class="body">
    <div class="calwrap">
      {#if status === 'error'}
        <div class="notice err" role="alert">
          <h3>Couldn’t load {title}</h3>
          <p>The log didn’t answer. Your sessions are safe.</p>
          <button type="button" class="ghost" onclick={load}>Try again</button>
        </div>
      {:else}
        <ExerciseCalendar
          {view}
          {items}
          {today}
          {batch}
          loading={status === 'loading'}
          {celebrate}
          onpick={openLog}
          ondone={() => (celebrate = null)}
        />
        {#if status === 'loading'}<p class="sr-only" role="status">Loading {title}…</p>{/if}
      {/if}
    </div>

    <aside class="side" aria-label="Month summary">
      <dl class="stats" aria-busy={status === 'loading'}>
        <div class="stat big">
          <dt>Sessions</dt>
          <dd>{status === 'ready' ? stats.total : '–'}</dd>
        </div>
        <div class="stat big">
          <dt>Active days</dt>
          <dd>{status === 'ready' ? stats.days : '–'}</dd>
        </div>
        {#each TYPES as t (t.id)}
          <div class="stat">
            <dt><ExerciseGlyph type={t.id} size={18} /> {t.label}</dt>
            <dd>{status === 'ready' ? stats.per[t.id] : '–'}</dd>
          </div>
        {/each}
      </dl>

      {#if status === 'ready' && stats.total === 0}
        <div class="empty">
          {#if atCurrent}
            <p class="lead">A clean slate.</p>
            <p>Nothing on the board for {monthShort} yet. The first square is always the hardest one to fill: log today’s lift or lap and start the streak.</p>
          {:else}
            <p class="lead">A quiet month.</p>
            <p>No sessions were logged for {title}. Use the arrows to find the months you did train.</p>
          {/if}
        </div>
      {/if}

      <div class="legend">
        <p class="lg-title">How to read it</p>
        <div class="scale" aria-hidden="true">
          <span>None</span><i class="s0"></i><i class="s1"></i><i class="s2"></i><i class="s3"></i><i class="s4"></i><span>More</span>
        </div>
        <ul>
          <li><ExerciseGlyph type="weight_training" size={18} /> Weight training</li>
          <li><ExerciseGlyph type="swimming" size={18} /> Swimming</li>
          <li><span class="chip">×2</span> Several sessions that day</li>
          <li><span class="dia" aria-hidden="true"></span> Today</li>
          <li><span class="fut" aria-hidden="true"></span> Future days can’t be logged</li>
        </ul>
        <p class="hint">Select any day up to today to log a session on it.</p>
      </div>
    </aside>
  </div>

  <p class="sr-only" role="status" aria-live="polite">{announcement}</p>
</section>

{#if dialog}
  <ExerciseLogDialog
    date={dialog.date}
    existing={dialog.date.slice(0, 7) === monthKey(view) ? items.filter((s) => s.date === dialog.date).length : 0}
    onlogged={logged}
    onclose={closeDialog}
  />
{/if}

<style>
  .exercise { display: flex; flex-direction: column; gap: 1.25rem; min-height: 100%; }
  .head { display: flex; align-items: flex-end; justify-content: space-between; gap: 1rem; flex-wrap: wrap; }
  .eyebrow { margin: 0 0 0.2rem; font-size: 0.75rem; font-weight: 600; letter-spacing: 0.16em; text-transform: uppercase; color: var(--old-rose); }
  h1 { margin: 0; font-family: var(--font-display); font-size: clamp(2.2rem, 4vw, 3.2rem); line-height: 1; font-weight: 600; letter-spacing: -0.02em; color: var(--space-indigo); font-variation-settings: 'opsz' 144; }

  button { font: inherit; cursor: pointer; }
  .log { display: inline-flex; align-items: center; gap: 0.45rem; font-weight: 600; padding: 0.7rem 1.2rem; color: #fff; background: var(--dusty-lavender); border: 0; box-shadow: 5px 5px 0 var(--space-indigo); transition: transform 150ms ease, box-shadow 150ms ease, background-color 150ms ease; }
  .log:hover { background: var(--amethyst-smoke); transform: translate(2px, 2px); box-shadow: 3px 3px 0 var(--space-indigo); }

  .toolbar { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 0.75rem 1.5rem; border-bottom: 2px solid var(--space-indigo); padding-bottom: 0.9rem; }
  h2 { margin: 0; font-family: var(--font-display); font-size: 1.7rem; font-weight: 600; letter-spacing: -0.01em; color: var(--space-indigo); }
  .nav { display: flex; gap: 0.4rem; }
  .step, .todaybtn { display: inline-flex; align-items: center; justify-content: center; height: 2.4rem; font-weight: 600; color: var(--space-indigo); background: #fff; border: 2px solid #8a8aa0; transition: background-color 150ms ease, border-color 150ms ease; }
  .step { width: 2.4rem; padding: 0; }
  .todaybtn { padding: 0 0.9rem; }
  .step:hover:not(:disabled), .todaybtn:hover:not(:disabled) { border-color: var(--space-indigo); background: #eeecf3; }
  .step:disabled, .todaybtn:disabled { color: #6b6b80; border-color: #c9c6d3; cursor: default; }

  .body { display: grid; grid-template-columns: minmax(0, 36rem) minmax(15rem, 20rem); gap: 1.5rem 2.5rem; align-items: start; }
  .calwrap { padding: 1.1rem 1.1rem 1.25rem; background: #fff; border: 1px solid #cfcbd9; box-shadow: 4px 4px 0 rgba(59, 59, 88, 0.1); }

  .side { display: flex; flex-direction: column; gap: 1rem; }
  .stats { margin: 0; display: grid; grid-template-columns: 1fr 1fr; gap: 0.6rem; }
  .stat { margin: 0; padding: 0.55rem 0.8rem; background: #fff; border: 1px solid #cfcbd9; border-left: 4px solid var(--amethyst-smoke); }
  .stat dt { display: flex; align-items: center; gap: 0.35rem; font-size: 0.72rem; font-weight: 700; letter-spacing: 0.08em; text-transform: uppercase; color: #4a4a5c; }
  .stat dd { margin: 0.15rem 0 0; font-family: var(--font-display); font-size: 1.5rem; font-weight: 600; line-height: 1.1; font-variant-numeric: tabular-nums; color: var(--space-indigo); }
  .stat.big { grid-column: span 1; background: var(--space-indigo); border-color: var(--space-indigo); border-left-color: var(--rosy-taupe); }
  .stat.big dt { color: #fff; }
  .stat.big dd { color: #fff; font-size: 2.1rem; }

  .empty { padding: 0.9rem 1rem; background: #fff; border: 2px dashed #8a8aa0; }
  .empty p { margin: 0; line-height: 1.5; color: #4a4a5c; }
  .empty .lead { margin-bottom: 0.2rem; font-family: var(--font-display); font-size: 1.35rem; font-weight: 600; color: var(--space-indigo); }

  .legend { padding: 0.8rem 1rem; background: #f6f5f8; border: 1px solid #cfcbd9; font-size: 0.85rem; color: #4a4a5c; }
  .lg-title { margin: 0 0 0.5rem; font-size: 0.72rem; font-weight: 700; letter-spacing: 0.12em; text-transform: uppercase; color: var(--old-rose); }
  .scale { display: flex; align-items: center; gap: 0.3rem; margin-bottom: 0.7rem; }
  .scale span { font-size: 0.78rem; }
  .scale i { width: 1.15rem; height: 1.15rem; border-radius: 4px; border: 1px solid #8a8aa0; }
  .s0 { background: #fff; } .s1 { background: #ead9eb; } .s2 { background: #c9a0ca; }
  .s3 { background: #783d78; border-color: #783d78 !important; } .s4 { background: #3b3b58; border-color: #3b3b58 !important; }
  .legend ul { margin: 0; padding: 0; list-style: none; display: grid; gap: 0.4rem; }
  .legend li { display: flex; align-items: center; gap: 0.5rem; color: var(--space-indigo); }
  .chip { padding: 0.05rem 0.35rem; font-size: 0.68rem; font-weight: 700; border-radius: 999px; color: #fff; background: var(--space-indigo); }
  .dia { width: 8px; height: 8px; margin: 0 0.4rem; background: var(--space-indigo); transform: rotate(45deg); }
  .fut { width: 1.15rem; height: 1.15rem; border-radius: 4px; border: 1px dashed #8a8aa0; background: #f6f5f8; }
  .hint { margin: 0.7rem 0 0; font-style: italic; }

  .notice { display: flex; flex-direction: column; align-items: flex-start; gap: 0.5rem; padding: 2.5rem 1.25rem; border: 1px solid #cfcbd9; border-left: 6px solid #a4161a; background: #fff; /* matches the grid height: 6 rows + header */ min-height: 20rem; box-sizing: border-box; justify-content: center; }
  .notice h3 { margin: 0; font-family: var(--font-display); font-size: 1.5rem; color: var(--space-indigo); }
  .notice p { margin: 0 0 0.5rem; color: #4a4a5c; }
  .ghost { font-weight: 600; padding: 0.55rem 1.1rem; color: var(--space-indigo); background: #fff; border: 2px solid var(--space-indigo); }
  .ghost:hover { background: #eeecf3; }

  @media (max-width: 1100px) { .body { grid-template-columns: minmax(0, 1fr); } .calwrap { max-width: 36rem; } }
  @media (prefers-reduced-motion: reduce) {
    .log, .step, .todaybtn { transition: none; }
    .log:hover { transform: none; }
  }
</style>
