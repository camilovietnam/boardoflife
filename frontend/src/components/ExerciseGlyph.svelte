<script>
  // Decorative per-type glyph (the text label always travels with it). Uses currentColor.
  let { type, size = 16 } = $props();
</script>

<svg viewBox="0 0 24 24" width={size} height={size} aria-hidden="true" focusable="false" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
  {#if type === 'weight_training'}
    <!-- Dumbbell: bar, two plates each side. -->
    <path d="M7 12h10" />
    <path d="M5 8v8M2.5 10v4" />
    <path d="M19 8v8M21.5 10v4" />
  {:else}
    <!-- Swimming: two rolling waves under a head. -->
    <circle cx="16.5" cy="5.5" r="1.8" />
    <path d="M3 11.5c2-2 3.5-2 5.5 0s3.5 2 5.5 0 3.5-2 5.5 0" />
    <path d="M3 17.5c2-2 3.5-2 5.5 0s3.5 2 5.5 0 3.5-2 5.5 0" />
  {/if}
</svg>
