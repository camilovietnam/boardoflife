<script>
  import { onMount } from 'svelte';
  import { createMindfulnessSession, ApiError } from '../api.js';
  import MindfulnessGlyph from './MindfulnessGlyph.svelte';
  import { formatLong } from '../exercise.js';
  import { KINDS, kindLabel, tally } from '../mindfulness.js';

  // Native <dialog>: showModal() traps focus, makes the page inert and handles Escape.
  // Shows what the day already holds, then a form to log another event.
  // The parent returns focus to the trigger when `onclose` fires.
  let { date, entries = [], types = [], typesStatus = 'ready', onretrytypes, onmanage, onlogged, onclose } = $props();

  const NOTE_MAX = 500;

  let dialogEl;
  let typeId = $state(null);
  let note = $state('');
  let pending = $state(false);
  let errors = $state({});
  let formError = $state('');

  const when = $derived(formatLong(date));
  const chosen = $derived(types.find((t) => t.id === typeId) ?? null);
  const day = $derived(tally(entries));
  const groups = $derived(
    KINDS.map((k) => ({ ...k, list: types.filter((t) => t.kind === k.id) })).filter((g) => g.list.length),
  );

  onMount(() => dialogEl.showModal());

  async function submit(event) {
    event.preventDefault();
    if (pending) return;
    errors = {};
    formError = '';
    if (!chosen) {
      errors = { type_id: 'Choose what happened: pick one of the event types.' };
      dialogEl.querySelector('input[name="type"]')?.focus();
      return;
    }
    pending = true;
    try {
      const saved = await createMindfulnessSession({ type_id: chosen.id, date, note: note.trim() });
      onlogged(saved);
      dialogEl.close();
    } catch (err) {
      pending = false;
      if (err instanceof ApiError && err.status === 400) {
        errors = err.fields ?? {};
        if (!Object.keys(errors).length) formError = err.message || 'Please check your choice.';
        const first = Object.keys(errors)[0];
        if (first === 'type_id') dialogEl.querySelector('input[name="type"]')?.focus();
        else if (first === 'note') dialogEl.querySelector('textarea')?.focus();
      } else if (err instanceof ApiError && err.status === 429) {
        formError = 'Too many requests, try again in a moment.';
      } else if (!(err instanceof ApiError && err.status === 401)) {
        // 401 is handled globally: the app is already returning to the sign-in page.
        formError = 'Could not save right now. Please try again.';
      }
    }
  }
</script>

{#snippet fieldError(id, msg)}
  <p {id} class="error" role="alert">
    <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10" /><path d="M12 7v6" /><path d="M12 16.5v.01" /></svg>
    <span>{msg}</span>
  </p>
{/snippet}

<dialog bind:this={dialogEl} aria-labelledby="mf-log-title" aria-describedby="mf-log-summary" {onclose}>
  <form onsubmit={submit} novalidate>
    <header>
      <p class="eyebrow">{entries.length ? 'Day detail' : 'New event'}</p>
      <h2 id="mf-log-title">Log an event</h2>
      <p class="when"><svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3.5" y="5" width="17" height="15" rx="2" /><path d="M3.5 10h17M8 3v4M16 3v4" /></svg> {when}</p>
    </header>

    <section class="entries" aria-labelledby="mf-entries-title">
      <h3 id="mf-entries-title">
        On this day
        {#if entries.length}<span class="tot">{day.pos} positive · {day.neg} negative</span>{/if}
      </h3>
      {#if entries.length}
        <ul>
          {#each entries as s (s.id)}
            <li class:neg={s.kind === 'negative'}>
              <span class="ico"><MindfulnessGlyph icon={s.icon} size={20} /></span>
              <span class="txt">
                <span class="nm">{s.type_name}</span>
                {#if s.note}<span class="nt">{s.note}</span>{/if}
              </span>
              <span class="kind" class:neg={s.kind === 'negative'}>{s.kind === 'negative' ? '▼' : '▲'} {kindLabel(s.kind)}</span>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="none">Nothing logged for this day yet.</p>
      {/if}
    </section>

    {#if typesStatus === 'loading'}
      <div class="notice" aria-busy="true"><p role="status">Loading your event types…</p></div>
    {:else if typesStatus === 'error'}
      <div class="notice err" role="alert">
        <p>Couldn’t load your event types.</p>
        <button type="button" class="ghost sm" onclick={onretrytypes}>Try again</button>
      </div>
    {:else if types.length === 0}
      <div class="notice">
        <p>You have no event types yet. Create one to start logging.</p>
        <button type="button" class="ghost sm" onclick={onmanage}>Manage types</button>
      </div>
    {:else}
      <div class="picker" aria-describedby={errors.type_id ? 'mf-type-err' : undefined}>
        {#each groups as g (g.id)}
          <fieldset class="group" class:negative={g.id === 'negative'}>
            <legend>{g.group}</legend>
            <div class="choices">
              {#each g.list as t (t.id)}
                <label class:on={typeId === t.id}>
                  <input type="radio" name="type" value={t.id} bind:group={typeId} />
                  <MindfulnessGlyph icon={t.icon} size={28} />
                  <span class="name">{t.name}</span>
                  <span class="kt">{g.id === 'negative' ? '▼ Negative' : '▲ Positive'}</span>
                </label>
              {/each}
            </div>
          </fieldset>
        {/each}
        {#if errors.type_id}{@render fieldError('mf-type-err', errors.type_id)}{/if}
      </div>

      <div class="field">
        <label for="mf-note">Note <span class="opt">(optional)</span></label>
        <textarea
          id="mf-note"
          name="note"
          rows="3"
          maxlength={NOTE_MAX}
          placeholder="What was going on? How did it feel?"
          bind:value={note}
          aria-invalid={errors.note ? 'true' : undefined}
          aria-describedby={`mf-note-count${errors.note ? ' mf-note-err' : ''}`}
        ></textarea>
        <p id="mf-note-count" class="count">{note.length} / {NOTE_MAX}</p>
        {#if errors.note}{@render fieldError('mf-note-err', errors.note)}{/if}
      </div>
    {/if}

    {#if errors.date}{@render fieldError('mf-date-err', `Date: ${errors.date}`)}{/if}

    <div id="mf-log-summary" class="summary">
      {#if chosen}
        <p>
          You are about to log <strong>{chosen.name}</strong> on <strong>{when}</strong>.
          This will {chosen.kind === 'negative' ? 'lower' : 'raise'} your Mindfulness health by 1.
        </p>
      {:else}
        <p>Pick an event to see exactly what will be logged on <strong>{when}</strong>.</p>
      {/if}
      <p class="note">Events can’t be edited or removed yet, so check the day before you confirm.</p>
    </div>

    {#if formError}{@render fieldError('mf-form-err', formError)}{/if}

    <footer>
      <button type="button" class="ghost" onclick={() => dialogEl.close()}>Close</button>
      <button type="submit" class="primary" disabled={pending || typesStatus !== 'ready' || types.length === 0}>
        {pending ? 'Saving…' : chosen ? `Log ${chosen.name}` : 'Log event'}
      </button>
    </footer>
  </form>
</dialog>

<style>
  dialog {
    width: min(38rem, calc(100vw - 2rem)); max-height: calc(100vh - 2rem); padding: 0; overflow: auto;
    border: 2px solid var(--space-indigo); background: #fff; color: var(--space-indigo);
    box-shadow: 10px 10px 0 var(--space-indigo); font-family: var(--font-body);
  }
  dialog[open] { animation: pop 260ms cubic-bezier(0.2, 0.8, 0.2, 1); }
  dialog::backdrop { background: rgba(59, 59, 88, 0.55); backdrop-filter: blur(2px); }
  @keyframes pop { from { opacity: 0; transform: translateY(14px); } to { opacity: 1; transform: none; } }

  form { padding: 1.75rem 2rem 1.5rem; }
  header { margin-bottom: 1.1rem; }
  .eyebrow { margin: 0 0 0.25rem; font-size: 0.75rem; font-weight: 600; letter-spacing: 0.14em; text-transform: uppercase; color: var(--old-rose); }
  h2 { margin: 0; font-family: var(--font-display); font-size: 2rem; font-weight: 600; letter-spacing: -0.01em; }
  .when { display: inline-flex; align-items: center; gap: 0.4rem; margin: 0.6rem 0 0; padding: 0.3rem 0.65rem; font-weight: 700; background: #eeecf3; border-left: 4px solid var(--amethyst-smoke); }

  .entries { margin: 0 0 1.1rem; padding: 0.7rem 0.9rem; background: #f6f5f8; border: 1px solid #cfcbd9; }
  .entries h3 { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 0.3rem 1rem; margin: 0 0 0.4rem; font-size: 0.72rem; font-weight: 700; letter-spacing: 0.12em; text-transform: uppercase; color: var(--old-rose); }
  .tot { font-size: 0.78rem; letter-spacing: 0.02em; text-transform: none; color: #4a4a5c; font-variant-numeric: tabular-nums; }
  .entries ul { margin: 0; padding: 0; list-style: none; display: grid; gap: 0.4rem; max-height: 11rem; overflow-y: auto; }
  .entries li { display: flex; align-items: flex-start; gap: 0.6rem; padding: 0.4rem 0.6rem; background: #fff; border: 1px solid #cfcbd9; border-left: 4px solid #1d6b57; }
  .entries li.neg { border-left: 4px dashed #9a3412; }
  .ico { flex: none; display: inline-flex; margin-top: 0.1rem; }
  .txt { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 0.1rem; }
  .nm { font-weight: 700; overflow-wrap: anywhere; }
  .nt { font-size: 0.85rem; color: #4a4a5c; font-style: italic; white-space: pre-line; overflow-wrap: anywhere; }
  .kind { flex: none; padding: 0.05rem 0.45rem; font-size: 0.7rem; font-weight: 700; letter-spacing: 0.06em; text-transform: uppercase; color: #fff; background: #1d6b57; border-radius: 999px; }
  .kind.neg { background: #9a3412; border-radius: 0; clip-path: polygon(0 4px, 4px 0, 100% 0, 100% calc(100% - 4px), calc(100% - 4px) 100%, 0 100%); }
  .none { margin: 0; font-style: italic; color: #4a4a5c; }

  .picker { margin: 0 0 1rem; }
  .group { margin: 0 0 0.9rem; padding: 0; border: 0; min-width: 0; }
  legend { padding: 0; margin-bottom: 0.45rem; font-size: 0.875rem; font-weight: 700; }
  .group.negative legend { color: #7a2a05; }
  .choices { display: grid; grid-template-columns: repeat(auto-fill, minmax(8.5rem, 1fr)); gap: 0.6rem; }
  .choices label {
    position: relative; display: flex; flex-direction: column; align-items: center; gap: 0.3rem; padding: 0.85rem 0.4rem 0.6rem;
    cursor: pointer; text-align: center; font-weight: 600; background: #fff; border: 2px solid #8a8aa0;
    transition: background-color 150ms ease, border-color 150ms ease;
  }
  .negative .choices label { border-style: dashed; border-color: #9a3412; }
  .choices label:hover:not(.on) { border-color: var(--space-indigo); background: #f6f5f8; }
  .choices label.on { background: var(--space-indigo); color: #fff; border-color: var(--space-indigo); border-style: solid; box-shadow: 4px 4px 0 var(--amethyst-smoke); }
  .negative .choices label.on { background: #7a2a05; border-color: #7a2a05; box-shadow: 4px 4px 0 #9a3412; }
  .choices input { position: absolute; opacity: 0; inset: 0; margin: 0; cursor: pointer; }
  .choices label:has(input:focus-visible) { outline: 3px solid var(--amethyst-smoke); outline-offset: 2px; }
  .name { overflow-wrap: anywhere; line-height: 1.2; }
  .kt { font-size: 0.68rem; font-weight: 700; letter-spacing: 0.06em; text-transform: uppercase; }

  .field { margin: 0 0 1rem; }
  .field label { display: block; margin-bottom: 0.4rem; font-size: 0.875rem; font-weight: 600; }
  .opt { font-weight: 400; color: #4a4a5c; }
  textarea { width: 100%; box-sizing: border-box; font: inherit; padding: 0.65rem 0.8rem; color: var(--space-indigo); background: #fff; border: 2px solid #8a8aa0; border-radius: 0; resize: vertical; min-height: 4.5rem; }
  textarea:hover { border-color: var(--space-indigo); }
  textarea:focus-visible { outline: 3px solid var(--amethyst-smoke); outline-offset: 2px; }
  textarea[aria-invalid='true'] { border-color: #a4161a; }
  .count { margin: 0.25rem 0 0; text-align: right; font-size: 0.78rem; font-variant-numeric: tabular-nums; color: #4a4a5c; }

  .summary { margin: 0 0 1rem; padding: 0.7rem 0.9rem; background: #f6f5f8; border: 1px dashed #8a8aa0; }
  .summary p { margin: 0; line-height: 1.45; }
  .summary .note { margin-top: 0.35rem; font-size: 0.82rem; color: #4a4a5c; }

  .notice { display: flex; flex-direction: column; align-items: flex-start; gap: 0.5rem; margin: 0 0 1rem; padding: 0.9rem 1rem; border: 2px dashed #8a8aa0; }
  .notice p { margin: 0; line-height: 1.45; }
  .notice.err { border-style: solid; border-color: #cfcbd9; border-left: 6px solid #a4161a; }

  .error { display: flex; align-items: flex-start; gap: 0.45rem; margin: 0.5rem 0 0.8rem; padding: 0.45rem 0.7rem; font-size: 0.875rem; font-weight: 600; color: #8a1015; background: #fdecec; border-left: 4px solid #a4161a; }
  .error svg { flex: none; margin-top: 0.1rem; }

  footer { display: flex; justify-content: flex-end; gap: 0.9rem; margin-top: 1.25rem; }
  button { font: inherit; font-weight: 600; cursor: pointer; }
  footer button { padding: 0.7rem 1.3rem; }
  .primary { color: #fff; background: var(--dusty-lavender); border: 2px solid var(--dusty-lavender); box-shadow: 4px 4px 0 var(--space-indigo); transition: transform 150ms ease, box-shadow 150ms ease, background-color 150ms ease; }
  .primary:hover:not(:disabled) { background: var(--amethyst-smoke); border-color: var(--amethyst-smoke); transform: translate(2px, 2px); box-shadow: 2px 2px 0 var(--space-indigo); }
  .primary:disabled { opacity: 0.75; cursor: default; }
  .ghost { color: var(--space-indigo); background: #fff; border: 2px solid var(--space-indigo); }
  .ghost:hover { background: #eeecf3; }
  .ghost.sm { padding: 0.4rem 0.9rem; font-size: 0.875rem; }

  @media (prefers-reduced-motion: reduce) {
    dialog[open] { animation: none; }
    .primary, .choices label { transition: none; }
    .primary:hover:not(:disabled) { transform: none; }
  }
</style>
