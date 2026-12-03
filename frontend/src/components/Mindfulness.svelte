<script>
  import { onMount, onDestroy, tick } from 'svelte';
  import { listMindfulnessSessions, listMindfulnessTypes } from '../api.js';
  import MindfulnessCalendar from './MindfulnessCalendar.svelte';
  import MindfulnessLogDialog from './MindfulnessLogDialog.svelte';
  import MindfulnessTypesDialog from './MindfulnessTypesDialog.svelte';
  import MindfulnessGlyph from './MindfulnessGlyph.svelte';
  import HealthBar from './HealthBar.svelte';
  import {
    localISO, monthKey, shiftMonth, sameMonth, formatMonth, formatMonthDay, parseISO,
  } from '../exercise.js';
  import { tally, distinctTypes } from '../mindfulness.js';

  const now = new Date();
  let today = $state(localISO(now));
  let view = $state({ y: now.getFullYear(), m: now.getMonth() });
  let items = $state([]);
  let status = $state('loading'); // month sessions: 'loading' | 'ready' | 'error'
  let types = $state([]);
  let typesStatus = $state('loading'); // 'loading' | 'ready' | 'error' (independent of the month)
  let batch = $state(0); // bump to replay the staggered reveal
  let announcement = $state('');
  let dialog = $state(null); // { date } while the log dialog is open
  let typesOpen = $state(false);
  let celebrate = $state(null);
  let logBtn;
  let manageBtn;
  let healthbar;
  let trigger = null;
  let controller;
  let typesController;
  let seq = 0;
  let typesSeq = 0;

  const thisMonth = $derived({ y: Number(today.slice(0, 4)), m: Number(today.slice(5, 7)) - 1 });
  const atCurrent = $derived(sameMonth(view, thisMonth));
  const title = $derived(formatMonth(view));
  const monthLong = $derived(new Intl.DateTimeFormat('en-US', { month: 'long' }).format(new Date(view.y, view.m, 1)));

  const stats = $derived.by(() => {
    const t = tally(items);
    const posDays = new Set(items.filter((s) => s.kind !== 'negative').map((s) => s.date)).size;
    const negDays = new Set(items.filter((s) => s.kind === 'negative').map((s) => s.date));
    const top = distinctTypes(items).sort((a, b) => b.n - a.n).slice(0, 4);
    const total = t.pos + t.neg;

    // Calm indicator: only what the loaded month can prove.
    let calm;
    if (atCurrent) {
      const past = [...negDays].filter((d) => d <= today).sort();
      if (past.length) {
        const last = past[past.length - 1];
        const n = Math.round((parseISO(today) - parseISO(last)) / 86400000);
        calm = { value: String(n), label: n === 1 ? 'day since your last negative event' : 'days since your last negative event', today: n === 0 };
      } else {
        const n = Number(today.slice(8, 10));
        calm = { value: String(n), label: `${n === 1 ? 'day' : 'days'} without a negative event this month` };
      }
    } else {
      const days = new Date(view.y, view.m + 1, 0).getDate();
      calm = { value: String(days - negDays.size), label: `negative-free ${days - negDays.size === 1 ? 'day' : 'days'} this month` };
    }
    return { ...t, total, posDays, top, calm };
  });

  async function load({ silent = false } = {}) {
    const mine = ++seq;
    controller?.abort();
    controller = new AbortController();
    if (!silent) {
      status = 'loading';
      items = [];
    }
    try {
      const res = await listMindfulnessSessions(monthKey(view), { signal: controller.signal });
      if (mine !== seq) return; // a newer month was requested
      items = Array.isArray(res?.items) ? res.items : [];
      status = 'ready';
      if (!silent) {
        batch += 1;
        const n = items.length;
        announcement = `${title}: ${n === 0 ? 'no events' : `${n} ${n === 1 ? 'event' : 'events'}`} logged.`;
      }
    } catch (err) {
      if (err?.name === 'AbortError' || mine !== seq) return;
      if (!silent) status = 'error'; // a failed silent refresh keeps what is on screen
    }
  }

  async function loadTypes({ silent = false } = {}) {
    const mine = ++typesSeq;
    typesController?.abort();
    typesController = new AbortController();
    if (!silent) typesStatus = 'loading';
    try {
      const res = await listMindfulnessTypes({ signal: typesController.signal });
      if (mine !== typesSeq) return;
      types = Array.isArray(res?.items) ? res.items : [];
      typesStatus = 'ready';
    } catch (err) {
      if (err?.name === 'AbortError' || mine !== typesSeq) return;
      if (!silent) typesStatus = 'error';
    }
  }

  // After any change to the types: counts, names (and so the day cells) may have changed.
  const typesChanged = () => Promise.all([loadTypes({ silent: true }), load({ silent: true })]);

  function go(next) {
    view = next;
    load();
  }

  const refreshToday = () => (today = localISO(new Date()));
  const onVisible = () => document.visibilityState === 'visible' && refreshToday();

  onMount(() => {
    document.addEventListener('visibilitychange', onVisible);
    load();
    loadTypes();
  });
  onDestroy(() => {
    seq += 1;
    typesSeq += 1;
    controller?.abort();
    typesController?.abort();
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

  function openManage(el) {
    trigger = el ?? manageBtn;
    dialog = null;
    typesOpen = true;
  }

  async function closeManage() {
    typesOpen = false;
    await tick();
    (trigger?.isConnected ? trigger : manageBtn)?.focus();
  }

  function logged(session) {
    healthbar?.refresh(); // the server already applied the health change; silent in-place read
    // Update in place when the session belongs to the month on screen.
    if (session.date.slice(0, 7) === monthKey(view)) {
      items = [...items, session];
      celebrate = { date: session.date };
    }
    loadTypes({ silent: true }); // session counts moved
    const word = session.kind === 'negative' ? 'negative' : 'positive';
    announcement = `Logged ${session.type_name} (${word}) on ${formatMonthDay(session.date)}.`;
  }

  const barPct = $derived(stats.total ? (stats.pos / stats.total) * 100 : 0);
</script>

<section class="mf" aria-labelledby="mindfulness-title">
  <header class="head">
    <div>
      <p class="eyebrow">State of mind</p>
      <h1 id="mindfulness-title">Mindfulness</h1>
      <HealthBar bind:this={healthbar} section="mindfulness" label="Mindfulness" />
    </div>
    <div class="actions">
      <button type="button" class="manage" bind:this={manageBtn} onclick={(e) => openManage(e.currentTarget)}>
        <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 7h10M18 7h2M4 17h2M10 17h10" /><circle cx="16" cy="7" r="2" /><circle cx="8" cy="17" r="2" /></svg>
        Manage types
      </button>
      <button type="button" class="log" bind:this={logBtn} onclick={(e) => openLog(today, e.currentTarget)}>
        <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5v14M5 12h14" /></svg>
        Log an event
      </button>
    </div>
  </header>

  {#if typesStatus === 'error'}
    <div class="strip" role="alert">
      <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10" /><path d="M12 7v6" /><path d="M12 16.5v.01" /></svg>
      <span>Your event types didn’t load, so logging is paused. The calendar still works.</span>
      <button type="button" class="linkbtn" onclick={() => loadTypes()}>Try again</button>
    </div>
  {/if}

  <div class="toolbar">
    <h2 id="mindfulness-month-title">{title}</h2>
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
          <p>The journal didn’t answer. Your events are safe.</p>
          <button type="button" class="ghost" onclick={() => load()}>Try again</button>
        </div>
      {:else}
        <MindfulnessCalendar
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
      <div class="balance" aria-busy={status === 'loading'}>
        <p class="lg-title">Balance this month</p>
        {#if status === 'ready'}
          <div class="bar" role="img" aria-label={`${stats.pos} positive and ${stats.neg} negative events, net ${stats.net > 0 ? '+' : stats.net < 0 ? '−' : ''}${Math.abs(stats.net)}`}>
            {#if stats.total}
              <span class="seg pos" style="width: {barPct}%"></span>
              <span class="seg neg" style="width: {100 - barPct}%"></span>
            {/if}
          </div>
          <dl class="counts">
            <div><dt><span class="sym" aria-hidden="true">▲</span> Positive</dt><dd>{stats.pos}</dd></div>
            <div><dt><span class="sym" aria-hidden="true">▼</span> Negative</dt><dd>{stats.neg}</dd></div>
            <div class="net"><dt>Net</dt><dd>{stats.net > 0 ? '+' : stats.net < 0 ? '−' : ''}{Math.abs(stats.net)}</dd></div>
          </dl>
        {:else}
          <div class="bar skeleton" aria-hidden="true"></div>
          <dl class="counts" aria-hidden="true"><div><dt>Positive</dt><dd>–</dd></div><div><dt>Negative</dt><dd>–</dd></div><div class="net"><dt>Net</dt><dd>–</dd></div></dl>
        {/if}
      </div>

      <dl class="stats" aria-busy={status === 'loading'}>
        <div class="stat">
          <dt>Uplifting days</dt>
          <dd>{status === 'ready' ? stats.posDays : '–'}</dd>
        </div>
        <div class="stat calm">
          <dt>Calm streak</dt>
          <dd>{status === 'ready' ? stats.calm.value : '–'}</dd>
          {#if status === 'ready'}<dd class="cap">{stats.calm.today ? 'a negative event happened today' : stats.calm.label}</dd>{/if}
        </div>
      </dl>

      {#if status === 'ready' && stats.top.length}
        <div class="top">
          <p class="lg-title">Most frequent</p>
          <ul>
            {#each stats.top as t (t.type_id)}
              <li class:neg={t.kind === 'negative'}>
                <MindfulnessGlyph icon={t.icon} size={18} />
                <span class="tn">{t.name}</span>
                <span class="tk">{t.kind === 'negative' ? '▼ Negative' : '▲ Positive'}</span>
                <span class="tc">×{t.n}</span>
              </li>
            {/each}
          </ul>
        </div>
      {/if}

      {#if status === 'ready' && stats.total === 0}
        <div class="empty">
          {#if atCurrent}
            <p class="lead">A blank page, for now.</p>
            <p>Nothing noted for {monthLong} yet. Notice what lifts you and what weighs you down; both belong here, and naming them is half the work.</p>
          {:else}
            <p class="lead">A quiet month.</p>
            <p>No events were logged for {title}. Use the arrows to visit the months you did keep track.</p>
          {/if}
        </div>
      {/if}

      <div class="legend">
        <p class="lg-title">How to read it</p>
        <div class="scale" aria-hidden="true">
          <span>Down</span><i class="n2"></i><i class="n1"></i><i class="s0"></i><i class="p1"></i><i class="p2"></i><i class="p3"></i><i class="p4"></i><span>Up</span>
        </div>
        <ul>
          <li><span class="chip pos" aria-hidden="true">+2</span> Positive events that day</li>
          <li><span class="chip neg" aria-hidden="true">−1</span> Negative events, also a dashed border</li>
          <li><span class="dia" aria-hidden="true"></span> Today</li>
          <li><span class="fut" aria-hidden="true"></span> Future days can’t be logged</li>
        </ul>
        <p class="hint">Shade shows the day’s balance: positives minus negatives. Select any day up to today to see it and log an event.</p>
      </div>
    </aside>
  </div>

  <p class="sr-only" role="status" aria-live="polite">{announcement}</p>
</section>

{#if dialog}
  <MindfulnessLogDialog
    date={dialog.date}
    entries={dialog.date.slice(0, 7) === monthKey(view) ? items.filter((s) => s.date === dialog.date) : []}
    {types}
    {typesStatus}
    onretrytypes={() => loadTypes()}
    onmanage={() => openManage(trigger)}
    onlogged={logged}
    onclose={closeDialog}
  />
{/if}

{#if typesOpen}
  <MindfulnessTypesDialog
    {types}
    status={typesStatus}
    onretry={() => loadTypes()}
    onchanged={typesChanged}
    onclose={closeManage}
  />
{/if}

<style>
  .mf { display: flex; flex-direction: column; gap: 1.25rem; min-height: 100%; }
  .head { display: flex; align-items: flex-end; justify-content: space-between; gap: 1rem; flex-wrap: wrap; }
  .eyebrow { margin: 0 0 0.2rem; font-size: 0.75rem; font-weight: 600; letter-spacing: 0.16em; text-transform: uppercase; color: var(--old-rose); }
  h1 { margin: 0; font-family: var(--font-display); font-size: clamp(2.2rem, 4vw, 3.2rem); line-height: 1; font-weight: 600; letter-spacing: -0.02em; color: var(--space-indigo); font-variation-settings: 'opsz' 144; }

  button { font: inherit; cursor: pointer; }
  .actions { display: flex; flex-wrap: wrap; gap: 0.9rem; align-items: center; }
  .log { display: inline-flex; align-items: center; gap: 0.45rem; font-weight: 600; padding: 0.7rem 1.2rem; color: #fff; background: var(--dusty-lavender); border: 0; box-shadow: 5px 5px 0 var(--space-indigo); transition: transform 150ms ease, box-shadow 150ms ease, background-color 150ms ease; }
  .log:hover { background: var(--amethyst-smoke); transform: translate(2px, 2px); box-shadow: 3px 3px 0 var(--space-indigo); }
  .manage { display: inline-flex; align-items: center; gap: 0.45rem; font-weight: 600; padding: 0.6rem 1rem; color: var(--space-indigo); background: #fff; border: 2px solid var(--space-indigo); }
  .manage:hover { background: #eeecf3; }

  .strip { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem 0.75rem; padding: 0.6rem 0.9rem; font-size: 0.9rem; font-weight: 600; color: #8a1015; background: #fdecec; border-left: 4px solid #a4161a; }
  .strip svg { flex: none; }
  .linkbtn { background: none; border: 0; padding: 0.2rem 0; font-weight: 600; color: var(--amethyst-smoke); text-decoration: underline; text-underline-offset: 3px; }
  .linkbtn:hover { color: var(--space-indigo); }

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
  .lg-title { margin: 0 0 0.5rem; font-size: 0.72rem; font-weight: 700; letter-spacing: 0.12em; text-transform: uppercase; color: var(--old-rose); }

  .balance { padding: 0.8rem 1rem; background: #fff; border: 1px solid #cfcbd9; border-left: 4px solid var(--amethyst-smoke); }
  .bar { display: flex; height: 1rem; background: #eceaf1; border: 2px solid var(--space-indigo); overflow: hidden; }
  .bar.skeleton { animation: breathe 1.4s ease-in-out infinite; }
  .seg { display: block; height: 100%; transition: width 500ms cubic-bezier(0.65, 0, 0.35, 1); }
  .seg.pos { background: #1d6b57; }
  /* Hatched, so the negative share reads without hue. */
  .seg.neg { background: repeating-linear-gradient(135deg, #9a3412 0 4px, #fde8d9 4px 7px); border-left: 2px solid var(--space-indigo); }
  .counts { display: grid; grid-template-columns: repeat(3, 1fr); gap: 0.4rem; margin: 0.6rem 0 0; }
  .counts div { margin: 0; }
  .counts dt { font-size: 0.72rem; font-weight: 700; letter-spacing: 0.06em; text-transform: uppercase; color: #4a4a5c; }
  .counts dd { margin: 0.1rem 0 0; font-family: var(--font-display); font-size: 1.6rem; font-weight: 600; line-height: 1.1; font-variant-numeric: tabular-nums; }
  .sym { font-size: 0.65rem; }
  .counts .net dd { color: var(--space-indigo); }

  .stats { margin: 0; display: grid; grid-template-columns: 1fr 1fr; gap: 0.6rem; }
  .stat { margin: 0; padding: 0.55rem 0.8rem; background: #fff; border: 1px solid #cfcbd9; border-left: 4px solid var(--amethyst-smoke); }
  .stat dt { font-size: 0.72rem; font-weight: 700; letter-spacing: 0.08em; text-transform: uppercase; color: #4a4a5c; }
  .stat dd { margin: 0.15rem 0 0; font-family: var(--font-display); font-size: 1.9rem; font-weight: 600; line-height: 1.1; font-variant-numeric: tabular-nums; color: var(--space-indigo); }
  .stat .cap { font-family: var(--font-body); font-size: 0.74rem; font-weight: 500; line-height: 1.3; color: #4a4a5c; }
  .stat.calm { background: var(--space-indigo); border-color: var(--space-indigo); border-left-color: var(--rosy-taupe); }
  .stat.calm dt, .stat.calm dd, .stat.calm .cap { color: #fff; }

  .top { padding: 0.7rem 1rem; background: #fff; border: 1px solid #cfcbd9; }
  .top ul { margin: 0; padding: 0; list-style: none; display: grid; gap: 0.35rem; }
  .top li { display: flex; align-items: center; gap: 0.5rem; font-size: 0.875rem; }
  .top li.neg :global(svg) { outline: 1.5px dashed currentColor; outline-offset: 1px; }
  .tn { flex: 1; min-width: 0; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .tk { font-size: 0.66rem; font-weight: 700; letter-spacing: 0.05em; text-transform: uppercase; color: #4a4a5c; }
  .tc { min-width: 1.8rem; text-align: right; font-weight: 700; font-variant-numeric: tabular-nums; }

  .empty { padding: 0.9rem 1rem; background: #fff; border: 2px dashed #8a8aa0; }
  .empty p { margin: 0; line-height: 1.5; color: #4a4a5c; }
  .empty .lead { margin-bottom: 0.2rem; font-family: var(--font-display); font-size: 1.35rem; font-weight: 600; color: var(--space-indigo); }

  .legend { padding: 0.8rem 1rem; background: #f6f5f8; border: 1px solid #cfcbd9; font-size: 0.85rem; color: #4a4a5c; }
  .scale { display: flex; align-items: center; gap: 0.2rem; margin-bottom: 0.7rem; }
  .scale span { font-size: 0.78rem; }
  .scale i { width: 1.05rem; height: 1.05rem; border-radius: 4px; border: 1px solid #8a8aa0; }
  .scale .n2 { background: #f6c9a8; border: 2px dashed #9a3412; } .scale .n1 { background: #fde8d9; border: 2px dashed #9a3412; }
  .s0 { background: #fff; }
  .p1 { background: #e1f1e9; } .p2 { background: #b5dcc9; }
  .p3 { background: #1d6b57; border-color: #1d6b57 !important; } .p4 { background: #0f4a3c; border-color: #0f4a3c !important; }
  .legend ul { margin: 0; padding: 0; list-style: none; display: grid; gap: 0.4rem; }
  .legend li { display: flex; align-items: center; gap: 0.5rem; color: var(--space-indigo); }
  .chip { padding: 0 0.35rem; font-size: 0.68rem; font-weight: 700; line-height: 1.3; color: #fff; }
  .chip.pos { background: #1d6b57; border-radius: 999px; }
  .chip.neg { background: #9a3412; clip-path: polygon(0 3px, 3px 0, 100% 0, 100% calc(100% - 3px), calc(100% - 3px) 100%, 0 100%); }
  .dia { width: 8px; height: 8px; margin: 0 0.4rem; background: var(--space-indigo); transform: rotate(45deg); }
  .fut { width: 1.15rem; height: 1.15rem; border-radius: 4px; border: 1px dashed #8a8aa0; background: #f6f5f8; }
  .hint { margin: 0.7rem 0 0; font-style: italic; line-height: 1.4; }

  .notice { display: flex; flex-direction: column; align-items: flex-start; gap: 0.5rem; padding: 2.5rem 1.25rem; border: 1px solid #cfcbd9; border-left: 6px solid #a4161a; background: #fff; min-height: 20rem; box-sizing: border-box; justify-content: center; }
  .notice h3 { margin: 0; font-family: var(--font-display); font-size: 1.5rem; color: var(--space-indigo); }
  .notice p { margin: 0 0 0.5rem; color: #4a4a5c; }
  .ghost { font-weight: 600; padding: 0.55rem 1.1rem; color: var(--space-indigo); background: #fff; border: 2px solid var(--space-indigo); }
  .ghost:hover { background: #eeecf3; }
  @keyframes breathe { 50% { opacity: 0.5; } }

  @media (max-width: 1100px) { .body { grid-template-columns: minmax(0, 1fr); } .calwrap { max-width: 36rem; } }
  @media (prefers-reduced-motion: reduce) {
    .log, .step, .todaybtn { transition: none; }
    .log:hover { transform: none; }
    .seg { transition: none; }
    .bar.skeleton { animation: none; }
  }
</style>
