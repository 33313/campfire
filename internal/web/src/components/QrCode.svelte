<script>
  import { encode } from "uqr";

  let { text, label } = $props();

  let code = $derived(encode(text, { ecc: "M", border: 4 }));
  let dark = $derived(code.data.flatMap((row, y) =>
    row.map((on, x) => (on ? `M${x} ${y}h1v1h-1z` : ""))).join(""));
</script>

<svg role="img" aria-label={label} width={code.size * 4} height={code.size * 4} viewBox="0 0 {code.size} {code.size}"
     shape-rendering="crispEdges" style="background:#fff;align-self:center">
  <path d={dark} fill="#000" />
</svg>
