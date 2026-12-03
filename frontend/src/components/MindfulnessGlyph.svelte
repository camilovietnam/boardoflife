<script>
  // Decorative glyph per icon key (the text name always travels with it). Uses currentColor.
  // Unknown keys fall back to a neutral diamond.
  let { icon, size = 18 } = $props();
</script>

<svg viewBox="0 0 24 24" width={size} height={size} aria-hidden="true" focusable="false" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
  {#if icon === 'lotus'}
    <path d="M12 4c3 3 3 9 0 14-3-5-3-11 0-14z" />
    <path d="M12 18c-4 0-8-2-9-7 4 0 7 1.5 9 4" />
    <path d="M12 18c4 0 8-2 9-7-4 0-7 1.5-9 4" />
  {:else if icon === 'phone_off'}
    <rect x="7" y="2.5" width="10" height="19" rx="2" />
    <path d="M12 18v.01" />
    <path d="M3 3l18 18" />
  {:else if icon === 'mountain'}
    <path d="M2 20l7-12 4 6 2.5-4L22 20z" />
  {:else if icon === 'people'}
    <circle cx="9" cy="8" r="3" />
    <path d="M3 20c0-4 3-6 6-6s6 2 6 6" />
    <circle cx="17" cy="9" r="2.5" />
    <path d="M17 14c3 0 5 2 5 5" />
  {:else if icon === 'flame'}
    <path d="M12 3c1 4 5 6 5 11a5 5 0 0 1-10 0c0-2 1-3 2-4 0 2 1 3 2 3 0-4-1-6 1-10z" />
  {:else if icon === 'heart'}
    <path d="M12 20s-8-5-8-11a4.5 4.5 0 0 1 8-2.5A4.5 4.5 0 0 1 20 9c0 6-8 11-8 11z" />
  {:else if icon === 'sun'}
    <circle cx="12" cy="12" r="4" />
    <path d="M12 2v3M12 19v3M2 12h3M19 12h3M5 5l2 2M17 17l2 2M19 5l-2 2M7 17l-2 2" />
  {:else if icon === 'moon'}
    <path d="M20 14.5A8.5 8.5 0 1 1 9.5 4a7 7 0 0 0 10.5 10.5z" />
  {:else if icon === 'leaf'}
    <path d="M5 19c0-9 5-14 15-14 0 10-5 15-14 15" />
    <path d="M5 19l8-8" />
  {:else if icon === 'water'}
    <path d="M12 3c4 5 6 8 6 11a6 6 0 0 1-12 0c0-3 2-6 6-11z" />
  {:else if icon === 'music'}
    <path d="M9 18V5l11-2v13" />
    <circle cx="6.5" cy="18" r="2.5" />
    <circle cx="17.5" cy="16" r="2.5" />
  {:else if icon === 'cloud'}
    <path d="M7 18a4.5 4.5 0 0 1-.5-9 6 6 0 0 1 11.5 1.5A3.8 3.8 0 0 1 17 18z" />
  {:else}
    <path d="M12 3l9 9-9 9-9-9z" />
  {/if}
</svg>
