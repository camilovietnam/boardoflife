<script>
  import { onMount } from 'svelte';
  import { createExerciseSession, ApiError } from '../api.js';
  import ExerciseGlyph from './ExerciseGlyph.svelte';
  import { TYPES, formatLong, typeLower } from '../exercise.js';

  // Native <dialog>: showModal() traps focus, makes the page inert and handles Escape.
  // The parent returns focus to the trigger when `onclose` fires.
  let { date, existing = 0, onlogged, onclose } = $props();

  let dialogEl;
  let type = $state('');
  let pending = $state(false);
  let errors = $state({});
  let formError = $state('');

  const when = $derived(formatLong(date));

  onMount(() => dialogEl.showModal());

  async function submit(event) {
    event.preventDefault();
    if (pending) return;
    errors = {};
    formError = '';
    if (!type) {
      errors = { type: 'Choose what you did: weight training or swimming.' };
      dialogEl.querySelector('input[name="type"]')?.focus();
      return;
    }
    pending = true;
    try {
      const saved = await createExerciseSession({ type, date });
      onlogged(saved);
      dialogEl.close();
    } catch (err) {
      pending = false;
      if (err instanceof ApiError && err.status === 400) {
        errors = err.fields ?? {};
        if (!Object.keys(errors).length) formError = err.message || 'Please check your choice.';
        const first = Object.keys(errors)[0];
        if (first === 'type') dialogEl.querySelector('input[name="type"]')?.focus();
      } else if (err instanceof ApiError && err.status === 429) {
        formError = 'Too many requests, try again in a moment.';
      } else if (!(err instanceof ApiError && err.status === 401)) {
        // 401 is handled globally: the app is already returning to the sign-in page.
        formError = 'Could not save right now. Please try again.';
      }
    }
  }
</script>

<dialog bind:this={dialogEl} aria-labelledby="ex-log-title" aria-describedby="ex-log-summary" {onclose}>
  <form onsubmit={submit} novalidate>
    <header>
      <p class="eyebrow">New session</p>
      <h2 id="ex-log-title">Log a session</h2>
      <p class="when"><svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3.5" y="5" width="17" height="15" rx="2" /><path d="M3.5 10h17M8 3v4M16 3v4" /></svg> {when}</p>
    </header>

    <fieldset class="field" aria-describedby={errors.type ? 'ex-type-err' : undefined}>
      <legend>What did you do?</legend>
      <div class="choices">
        {#each TYPES as t (t.id)}
          <label class:on={type === t.id}>
            <input type="radio" name="type" value={t.id} bind:group={type} />
            <ExerciseGlyph type={t.id} size={30} />
            <span class="name">{t.label}</span>
            <span class="tick" aria-hidden="true">{type === t.id ? '●' : '○'}</span>
          </label>
        {/each}
      </div>
      {#if errors.type}
        <p id="ex-type-err" class="error" role="alert">
          <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10" /><path d="M12 7v6" /><path d="M12 16.5v.01" /></svg>
          <span>{errors.type}</span>
        </p>
      {/if}
    </fieldset>

    {#if errors.date}
      <p class="error" role="alert">
        <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10" /><path d="M12 7v6" /><path d="M12 16.5v.01" /></svg>
        <span>Date: {errors.date}</span>
      </p>
    {/if}

    <div id="ex-log-summary" class="summary">
      {#if type}
        <p>You are about to log <strong>{typeLower(type)}</strong> on <strong>{when}</strong>.</p>
      {:else}
        <p>Pick a type to see exactly what will be logged on <strong>{when}</strong>.</p>
      {/if}
      {#if existing > 0}
        <p class="note">That day already has {existing} {existing === 1 ? 'session' : 'sessions'}; this adds another.</p>
      {/if}
      <p class="note">Sessions can’t be edited or removed yet, so check the day before you confirm.</p>
    </div>

    {#if formError}
      <p class="error banner" role="alert">
        <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10" /><path d="M12 7v6" /><path d="M12 16.5v.01" /></svg>
        <span>{formError}</span>
      </p>
    {/if}

    <footer>
      <button type="button" class="ghost" onclick={() => dialogEl.close()}>Cancel</button>
      <button type="submit" class="primary" disabled={pending}>
        {pending ? 'Saving…' : type ? `Log ${typeLower(type)}` : 'Log session'}
      </button>
    </footer>
  </form>
</dialog>

<style>
  dialog {
    width: min(30rem, calc(100vw - 2rem)); max-height: calc(100vh - 2rem); padding: 0; overflow: auto;
    border: 2px solid var(--space-indigo); background: #fff; color: var(--space-indigo);
    box-shadow: 10px 10px 0 var(--space-indigo); font-family: var(--font-body);
  }
  dialog[open] { animation: pop 260ms cubic-bezier(0.2, 0.8, 0.2, 1); }
  dialog::backdrop { background: rgba(59, 59, 88, 0.55); backdrop-filter: blur(2px); }
  @keyframes pop { from { opacity: 0; transform: translateY(14px); } to { opacity: 1; transform: none; } }

  form { padding: 1.75rem 2rem 1.5rem; }
  header { margin-bottom: 1.25rem; }
  .eyebrow { margin: 0 0 0.25rem; font-size: 0.75rem; font-weight: 600; letter-spacing: 0.14em; text-transform: uppercase; color: var(--old-rose); }
  h2 { margin: 0; font-family: var(--font-display); font-size: 2rem; font-weight: 600; letter-spacing: -0.01em; }
  .when { display: inline-flex; align-items: center; gap: 0.4rem; margin: 0.6rem 0 0; padding: 0.3rem 0.65rem; font-weight: 700; background: #eeecf3; border-left: 4px solid var(--amethyst-smoke); }

  .field { margin: 0 0 1rem; padding: 0; border: 0; min-width: 0; }
  legend { padding: 0; margin-bottom: 0.45rem; font-size: 0.875rem; font-weight: 600; }
  .choices { display: grid; grid-template-columns: 1fr 1fr; gap: 0.7rem; }
  .choices label {
    position: relative; display: flex; flex-direction: column; align-items: center; gap: 0.4rem; padding: 1rem 0.5rem 0.8rem;
    cursor: pointer; text-align: center; font-weight: 600; background: #fff; border: 2px solid #8a8aa0;
    transition: background-color 150ms ease, border-color 150ms ease;
  }
  .choices label:hover:not(.on) { border-color: var(--space-indigo); background: #f6f5f8; }
  .choices label.on { background: var(--space-indigo); color: #fff; border-color: var(--space-indigo); box-shadow: 4px 4px 0 var(--amethyst-smoke); }
  .choices input { position: absolute; opacity: 0; inset: 0; margin: 0; cursor: pointer; }
  .choices label:has(input:focus-visible) { outline: 3px solid var(--amethyst-smoke); outline-offset: 2px; }
  .tick { font-size: 0.8rem; }

  .summary { margin: 0 0 1rem; padding: 0.7rem 0.9rem; background: #f6f5f8; border: 1px dashed #8a8aa0; }
  .summary p { margin: 0; line-height: 1.45; }
  .summary .note { margin-top: 0.35rem; font-size: 0.82rem; color: #4a4a5c; }

  .error { display: flex; align-items: flex-start; gap: 0.45rem; margin: 0.5rem 0 0; padding: 0.45rem 0.7rem; font-size: 0.875rem; font-weight: 600; color: #8a1015; background: #fdecec; border-left: 4px solid #a4161a; }
  .error svg { flex: none; margin-top: 0.1rem; }
  .banner { margin: 0 0 1rem; }

  footer { display: flex; justify-content: flex-end; gap: 0.9rem; margin-top: 1.25rem; }
  footer button { font: inherit; font-weight: 600; padding: 0.7rem 1.3rem; cursor: pointer; }
  .primary { color: #fff; background: var(--dusty-lavender); border: 2px solid var(--dusty-lavender); box-shadow: 4px 4px 0 var(--space-indigo); transition: transform 150ms ease, box-shadow 150ms ease, background-color 150ms ease; }
  .primary:hover:not(:disabled) { background: var(--amethyst-smoke); border-color: var(--amethyst-smoke); transform: translate(2px, 2px); box-shadow: 2px 2px 0 var(--space-indigo); }
  .primary:disabled { opacity: 0.75; cursor: progress; }
  .ghost { color: var(--space-indigo); background: #fff; border: 2px solid var(--space-indigo); }
  .ghost:hover { background: #eeecf3; }

  @media (prefers-reduced-motion: reduce) {
    dialog[open] { animation: none; }
    .primary, .choices label { transition: none; }
    .primary:hover:not(:disabled) { transform: none; }
  }
</style>
