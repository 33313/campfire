<script>
  let { size = 16, lit = true, burning = false, crackle = false } = $props();
</script>

<svg class="mark" class:lit class:burning class:crackle width={size} height={size}
     viewBox="3 3 94 94" aria-hidden="true">
  <path class="flame" d="M56 3C60 22 86 36 86 62C86 76.4 77.7 87.7 65.6 92.9C67.8 89.5 69 85.4 69 81C69 67 56 61 54 48C50 63 31 68 31 81C31 85.4 32.2 89.5 34.4 92.9C22.3 87.7 14 76.4 14 62C14 47 24 39 29 25C35 31 39 37 41 45C49 35 54 20 56 3Z" />
</svg>
