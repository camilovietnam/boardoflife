<script>
  import { onMount, tick } from 'svelte';
  import { createMindfulnessType, updateMindfulnessType, deleteMindfulnessType, ApiError } from '../api.js';
  import MindfulnessGlyph from './MindfulnessGlyph.svelte';
  import { ICONS, KINDS, kindLabel, sessionsText } from '../mindfulness.js';

  // Manage the event types. Native <dialog>; the parent returns focus when `onclose` fires.
  // `onchanged` reloads the types (and the month) in the parent; the list below is derived
  // from the `types` prop so it always shows what the server last said.
  let { types = [], status = 'ready', onretry, onchanged, onclose } = $props();

  const NAME_MAX = 100;

  let dialogEl;
  let formEl;
  let editing = $state(null); // the Type being edited, or null when adding
  let name = $state('');
  let kind = $state('positive');
  let icon = $state('leaf');
  let pending = $state(false);
  let errors = $state({});
  let formError = $state('');
  let confirmId = $state(null);
  let busyId = $state(null);
  let deleteErrors = $state({}); // type id -> message, kept until the user acts again
  let announcement = $state('');

  const kindLocked = $derived(Boolean(editing && editing.session_count > 0));

  onMount(() => dialogEl.showModal());

  function resetForm() {
    editing = null;
    name = '';
    kind = 'positive';
    icon = 'leaf';
    errors = {};
    formError = '';
  }

  async function startEdit(t) {
    editing = t;
    name = t.name;
    kind = t.kind;
    icon = ICONS.some((i) => i.key === t.icon) ? t.icon : 'leaf';
    errors = {};
    formError = '';
    confirmId = null;
    await tick();
    formEl?.scrollIntoView({ block: 'nearest' });
    dialogEl.querySelector('#mt-name')?.focus();
  }

  async function submit(event) {
    event.preventDefault();
    if (pending) return;
    errors = {};
    formError = '';
    const payload = { name: name.trim(), kind, icon };
    if (!payload.name) {
      errors = { name: 'Enter a name for this type.' };
      dialogEl.querySelector('#mt-name')?.focus();
      return;
    }
    pending = true;
    try {
      const wasEditing = editing;
      const saved = wasEditing ? await updateMindfulnessType(wasEditing.id, payload) : await createMindfulnessType(payload);
      announcement = wasEditing ? `Saved “${saved.name}”.` : `Added “${saved.name}”.`;
      resetForm();
      await onchanged();
      if (wasEditing) await tick();
      dialogEl.querySelector(wasEditing ? `#mt-edit-${wasEditing.id}` : '#mt-name')?.focus();
    } catch (err) {
      if (err instanceof ApiError && (err.status === 400 || err.status === 409)) {
        errors = err.fields ?? {};
        if (!Object.keys(errors).length) formError = err.message || 'Please check the form.';
        else if (err.status === 409 && err.message && !errors.kind && !errors.name) formError = err.message;
        // A kind conflict means the count we hold is stale: refresh it.
        if (errors.kind) onchanged();
        const first = ['name', 'kind', 'icon'].find((k) => errors[k]);
        if (first === 'name') dialogEl.querySelector('#mt-name')?.focus();
        else if (first) dialogEl.querySelector(`input[name="${first}"]`)?.focus();
      } else if (err instanceof ApiError && err.status === 404) {
        formError = 'This type no longer exists. It has been removed from the list.';
        resetFormKeepError();
        onchanged();
      } else if (err instanceof ApiError && err.status === 429) {
        formError = 'Too many requests, try again in a moment.';
      } else if (!(err instanceof ApiError && err.status === 401)) {
        formError = 'Could not save right now. Please try again.';
      }
    } finally {
      pending = false;
    }
  }

  function resetFormKeepError() {
    const msg = formError;
    resetForm();
    formError = msg;
  }

  async function askDelete(t) {
    confirmId = t.id;
    deleteErrors = { ...deleteErrors, [t.id]: undefined };
    await tick();
    dialogEl.querySelector(`#mt-cancel-${t.id}`)?.focus();
  }

  async function doDelete(t) {
    busyId = t.id;
    try {
      await deleteMindfulnessType(t.id);
      announcement = `Deleted “${t.name}”.`;
      if (editing?.id === t.id) resetForm();
      confirmId = null;
      await onchanged();
      dialogEl.querySelector('#mt-name')?.focus();
    } catch (err) {
      confirmId = null;
      if (err instanceof ApiError && err.status === 409) {
        // The type is in use: nothing was deleted. Say so next to the item.
        const n = Number(err.data?.session_count ?? t.session_count) || 0;
        const why = n > 0 ? `${sessionsText(n)} ${n === 1 ? 'is' : 'are'} logged with it` : 'it has sessions logged';
        deleteErrors = { ...deleteErrors, [t.id]: `Can’t delete “${t.name}”: ${why}. Types with sessions can’t be removed.` };
        onchanged(); // keep the count fresh
        await tick();
        dialogEl.querySelector(`#mt-del-${t.id}`)?.focus();
      } else if (err instanceof ApiError && err.status === 404) {
        await onchanged();
      } else if (!(err instanceof ApiError && err.status === 401)) {
        deleteErrors = { ...deleteErrors, [t.id]: `Could not delete “${t.name}” right now. Please try again.` };
      }
    } finally {
      busyId = null;
    }
  }
</script>

{#snippet fieldError(id, msg)}
  <p {id} class="error" role="alert">
    <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10" /><path d="M12 7v6" /><path d="M12 16.5v.01" /></svg>
    <span>{msg}</span>
  </p>
{/snippet}

<dialog bind:this={dialogEl} aria-labelledby="mt-title" {onclose}>
  <div class="wrap">
    <header>
      <p class="eyebrow">Your vocabulary</p>
      <h2 id="mt-title">Event types</h2>
      <p class="lede">Name the things that lift you up and the things that weigh you down. Each logged event raises or lowers your Mindfulness health by 1.</p>
    </header>

    <section aria-labelledby="mt-list-title" class="listsec">
      <h3 id="mt-list-title">Your types <span class="n">({types.length})</span></h3>
      {#if status === 'loading'}
        <p class="muted" role="status">Loading types…</p>
      {:else if status === 'error'}
        <div class="notice err" role="alert">
          <p>Couldn’t load your types.</p>
          <button type="button" class="ghost sm" onclick={onretry}>Try again</button>
        </div>
      {:else if types.length === 0}
        <p class="muted">No types yet. Add your first one below.</p>
      {:else}
        <ul class="types">
          {#each types as t (t.id)}
            <li class:neg={t.kind === 'negative'} class:editing={editing?.id === t.id}>
              <div class="row">
                <span class="ico"><MindfulnessGlyph icon={t.icon} size={22} /></span>
                <span class="meta">
                  <span class="nm">{t.name}</span>
                  <span class="sub">
                    <span class="kind" class:neg={t.kind === 'negative'}>{t.kind === 'negative' ? '▼' : '▲'} {kindLabel(t.kind)}</span>
                    <span class="cnt">{t.session_count > 0 ? sessionsText(t.session_count) : 'No sessions'}</span>
                  </span>
                </span>
                {#if confirmId !== t.id}
                  <span class="acts">
                    <button type="button" id={`mt-edit-${t.id}`} class="link" onclick={() => startEdit(t)} aria-label={`Edit ${t.name}`}>Edit</button>
                    <button type="button" id={`mt-del-${t.id}`} class="link warn" onclick={() => askDelete(t)} aria-label={`Delete ${t.name}`} aria-describedby={deleteErrors[t.id] ? `mt-del-err-${t.id}` : undefined}>Delete</button>
                  </span>
                {/if}
              </div>
              {#if confirmId === t.id}
                <div class="confirm" role="group" aria-label={`Delete ${t.name}?`}>
                  <span>
                    Delete “{t.name}” for good?
                    {#if t.session_count > 0}<em>It has {sessionsText(t.session_count)}, so the server will refuse.</em>{/if}
                  </span>
                  <button type="button" class="danger" onclick={() => doDelete(t)} disabled={busyId === t.id}>{busyId === t.id ? 'Deleting…' : 'Yes, delete'}</button>
                  <button type="button" class="link" id={`mt-cancel-${t.id}`} onclick={() => (confirmId = null)}>Cancel</button>
                </div>
              {/if}
              {#if deleteErrors[t.id]}
                {@render fieldError(`mt-del-err-${t.id}`, deleteErrors[t.id])}
              {/if}
            </li>
          {/each}
        </ul>
      {/if}
    </section>

    <form bind:this={formEl} onsubmit={submit} novalidate class="form" aria-labelledby="mt-form-title">
      <h3 id="mt-form-title">{editing ? `Edit “${editing.name}”` : 'Add a type'}</h3>

      <div class="field">
        <label for="mt-name">Name</label>
        <input
          id="mt-name"
          name="name"
          type="text"
          bind:value={name}
          maxlength={NAME_MAX}
          autocomplete="off"
          aria-invalid={errors.name ? 'true' : undefined}
          aria-describedby={errors.name ? 'mt-name-err' : undefined}
        />
        {#if errors.name}{@render fieldError('mt-name-err', errors.name)}{/if}
      </div>

      <fieldset class="field" aria-describedby={kindLocked ? 'mt-kind-lock' : errors.kind ? 'mt-kind-err' : undefined}>
        <legend>Kind</legend>
        <div class="kinds">
          {#each KINDS as k (k.id)}
            <label class:on={kind === k.id} class:locked={kindLocked} class:negative={k.id === 'negative'}>
              <input type="radio" name="kind" value={k.id} bind:group={kind} disabled={kindLocked} />
              <span class="kt">{k.id === 'negative' ? '▼' : '▲'} {k.label}</span>
              <span class="kd">{k.group}</span>
            </label>
          {/each}
        </div>
        {#if kindLocked}
          <p id="mt-kind-lock" class="hint">
            The kind is locked because {sessionsText(editing.session_count)} {editing.session_count === 1 ? 'is' : 'are'} logged with this type. Create a new type if you need the other kind.
          </p>
        {/if}
        {#if errors.kind}{@render fieldError('mt-kind-err', errors.kind)}{/if}
      </fieldset>

      <fieldset class="field" aria-describedby={errors.icon ? 'mt-icon-err' : undefined}>
        <legend>Icon</legend>
        <div class="icons">
          {#each ICONS as i (i.key)}
            <label class:on={icon === i.key} title={i.label}>
              <input type="radio" name="icon" value={i.key} bind:group={icon} />
              <MindfulnessGlyph icon={i.key} size={24} />
              <span class="sr-only">{i.label}</span>
            </label>
          {/each}
        </div>
        {#if errors.icon}{@render fieldError('mt-icon-err', errors.icon)}{/if}
      </fieldset>

      {#if formError}{@render fieldError('mt-form-err', formError)}{/if}

      <div class="formacts">
        {#if editing}<button type="button" class="ghost" onclick={resetForm}>Cancel edit</button>{/if}
        <button type="submit" class="primary" disabled={pending}>
          {pending ? 'Saving…' : editing ? 'Save changes' : 'Add type'}
        </button>
      </div>
    </form>

    <footer>
      <button type="button" class="ghost" onclick={() => dialogEl.close()}>Done</button>
    </footer>
    <p class="sr-only" role="status" aria-live="polite">{announcement}</p>
  </div>
</dialog>

<style>
  dialog {
    width: min(40rem, calc(100vw - 2rem)); max-height: calc(100vh - 2rem); padding: 0; overflow: auto;
    border: 2px solid var(--space-indigo); background: #fff; color: var(--space-indigo);
    box-shadow: 10px 10px 0 var(--space-indigo); font-family: var(--font-body);
  }
  dialog[open] { animation: pop 260ms cubic-bezier(0.2, 0.8, 0.2, 1); }
  dialog::backdrop { background: rgba(59, 59, 88, 0.55); backdrop-filter: blur(2px); }
  @keyframes pop { from { opacity: 0; transform: translateY(14px); } to { opacity: 1; transform: none; } }

  .wrap { padding: 1.75rem 2rem 1.5rem; }
  header { margin-bottom: 1.1rem; }
  .eyebrow { margin: 0 0 0.25rem; font-size: 0.75rem; font-weight: 600; letter-spacing: 0.14em; text-transform: uppercase; color: var(--old-rose); }
  h2 { margin: 0; font-family: var(--font-display); font-size: 2rem; font-weight: 600; letter-spacing: -0.01em; }
  .lede { margin: 0.5rem 0 0; line-height: 1.5; color: #4a4a5c; }
  h3 { margin: 0 0 0.6rem; font-family: var(--font-display); font-size: 1.2rem; font-weight: 600; }
  .n { font-family: var(--font-body); font-size: 0.85rem; font-weight: 600; color: #4a4a5c; }
  .muted { margin: 0 0 1rem; font-style: italic; color: #4a4a5c; }

  .listsec { margin-bottom: 1.25rem; }
  .types { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.5rem; max-height: 16rem; overflow-y: auto; padding-right: 2px; }
  .types li { padding: 0.55rem 0.8rem; background: #fff; border: 1px solid #cfcbd9; border-left: 4px solid #1d6b57; }
  .types li.neg { border-left: 4px dashed #9a3412; }
  .types li.editing { background: #f6f5f8; box-shadow: inset 0 0 0 2px var(--amethyst-smoke); }
  .row { display: flex; align-items: center; gap: 0.7rem; }
  .ico { flex: none; display: inline-flex; }
  .meta { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 0.2rem; }
  .nm { font-weight: 700; overflow-wrap: anywhere; }
  .sub { display: flex; flex-wrap: wrap; align-items: center; gap: 0.2rem 0.7rem; }
  .kind { padding: 0.05rem 0.45rem; font-size: 0.7rem; font-weight: 700; letter-spacing: 0.06em; text-transform: uppercase; color: #fff; background: #1d6b57; border-radius: 999px; }
  .kind.neg { background: #9a3412; border-radius: 0; clip-path: polygon(0 4px, 4px 0, 100% 0, 100% calc(100% - 4px), calc(100% - 4px) 100%, 0 100%); }
  .cnt { font-size: 0.8rem; color: #4a4a5c; font-variant-numeric: tabular-nums; }
  .acts { display: flex; gap: 0.9rem; }

  button { font: inherit; cursor: pointer; }
  .link { background: none; border: 0; padding: 0.25rem 0; font-size: 0.85rem; font-weight: 600; color: var(--amethyst-smoke); text-decoration: underline; text-underline-offset: 3px; }
  .link:hover:not(:disabled) { color: var(--space-indigo); }
  .link.warn { color: #8a1015; }
  .confirm { display: flex; align-items: center; flex-wrap: wrap; gap: 0.5rem 0.9rem; margin-top: 0.5rem; padding: 0.5rem 0.7rem; font-size: 0.85rem; font-weight: 600; color: #8a1015; background: #fdecec; border-left: 4px solid #a4161a; }
  .confirm em { display: block; font-weight: 500; font-style: normal; }
  .danger { font-weight: 600; font-size: 0.85rem; padding: 0.35rem 0.8rem; color: #fff; background: #a4161a; border: 0; }
  .danger:hover:not(:disabled) { background: #8a1015; }

  .form { padding: 1rem 1.1rem 1.1rem; background: #f6f5f8; border: 1px solid #cfcbd9; }
  .field { margin: 0 0 1rem; padding: 0; border: 0; min-width: 0; }
  label, legend { font-size: 0.875rem; font-weight: 600; }
  .field > label { display: block; margin-bottom: 0.4rem; }
  legend { padding: 0; margin-bottom: 0.45rem; }
  input[type='text'] { width: 100%; box-sizing: border-box; font: inherit; padding: 0.65rem 0.8rem; color: var(--space-indigo); background: #fff; border: 2px solid #8a8aa0; border-radius: 0; }
  input[type='text']:hover { border-color: var(--space-indigo); }
  input[type='text']:focus-visible { outline: 3px solid var(--amethyst-smoke); outline-offset: 2px; }
  input[aria-invalid='true'] { border-color: #a4161a; }

  .kinds { display: grid; grid-template-columns: 1fr 1fr; gap: 0.6rem; }
  .kinds label { position: relative; display: flex; flex-direction: column; gap: 0.1rem; padding: 0.6rem 0.8rem; cursor: pointer; background: #fff; border: 2px solid #8a8aa0; }
  .kinds label.negative { border-style: dashed; border-color: #9a3412; }
  .kinds label:hover:not(.on):not(.locked) { border-color: var(--space-indigo); }
  .kinds label.on { background: var(--space-indigo); color: #fff; border-color: var(--space-indigo); border-style: solid; }
  .kinds label.on.negative { background: #7a2a05; border-color: #7a2a05; }
  .kinds label.locked { cursor: not-allowed; }
  .kinds label.locked:not(.on) { color: #6b6b80; border-color: #c9c6d3; }
  .kinds input { position: absolute; opacity: 0; inset: 0; margin: 0; cursor: inherit; }
  .kinds label:has(input:focus-visible) { outline: 3px solid var(--amethyst-smoke); outline-offset: 2px; }
  .kt { font-weight: 700; }
  .kd { font-size: 0.8rem; font-weight: 500; }
  .hint { margin: 0.5rem 0 0; padding: 0.45rem 0.7rem; font-size: 0.82rem; line-height: 1.4; color: var(--space-indigo); background: #fff; border-left: 4px solid var(--amethyst-smoke); }

  .icons { display: grid; grid-template-columns: repeat(auto-fill, minmax(3.2rem, 1fr)); gap: 0.45rem; }
  .icons label { position: relative; display: flex; align-items: center; justify-content: center; height: 3rem; cursor: pointer; background: #fff; border: 2px solid #8a8aa0; }
  .icons label:hover:not(.on) { border-color: var(--space-indigo); }
  .icons label.on { background: var(--space-indigo); color: #fff; border-color: var(--space-indigo); box-shadow: 3px 3px 0 var(--amethyst-smoke); }
  .icons input { position: absolute; opacity: 0; inset: 0; margin: 0; cursor: pointer; }
  .icons label:has(input:focus-visible) { outline: 3px solid var(--amethyst-smoke); outline-offset: 2px; }

  .error { display: flex; align-items: flex-start; gap: 0.45rem; margin: 0.5rem 0 0; padding: 0.45rem 0.7rem; font-size: 0.875rem; font-weight: 600; color: #8a1015; background: #fdecec; border-left: 4px solid #a4161a; }
  .error svg { flex: none; margin-top: 0.1rem; }
  .notice { display: flex; flex-direction: column; align-items: flex-start; gap: 0.5rem; margin-bottom: 1rem; padding: 0.9rem 1rem; border: 1px solid #cfcbd9; border-left: 6px solid #a4161a; }
  .notice p { margin: 0; }

  .formacts { display: flex; justify-content: flex-end; gap: 0.9rem; margin-top: 0.4rem; }
  .primary, .ghost { font-weight: 600; padding: 0.65rem 1.2rem; }
  .primary { color: #fff; background: var(--dusty-lavender); border: 2px solid var(--dusty-lavender); box-shadow: 4px 4px 0 var(--space-indigo); transition: transform 150ms ease, box-shadow 150ms ease, background-color 150ms ease; }
  .primary:hover:not(:disabled) { background: var(--amethyst-smoke); border-color: var(--amethyst-smoke); transform: translate(2px, 2px); box-shadow: 2px 2px 0 var(--space-indigo); }
  .primary:disabled { opacity: 0.75; cursor: progress; }
  .ghost { color: var(--space-indigo); background: #fff; border: 2px solid var(--space-indigo); }
  .ghost:hover { background: #eeecf3; }
  .ghost.sm { padding: 0.4rem 0.9rem; font-size: 0.875rem; }
  footer { display: flex; justify-content: flex-end; margin-top: 1.25rem; }

  @media (max-width: 520px) { .kinds { grid-template-columns: 1fr; } .wrap { padding: 1.25rem; } }
  @media (prefers-reduced-motion: reduce) {
    dialog[open] { animation: none; }
    .primary { transition: none; }
    .primary:hover:not(:disabled) { transform: none; }
  }
</style>
