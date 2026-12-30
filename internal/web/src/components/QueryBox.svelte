<script>
  import { untrack } from "svelte";
  import { FIELDS, FIELD, parse, complete, spanOf } from "../lib/csql.js";
  import { values, ensure } from "../lib/catalog.svelte.js";

  let { value = $bindable(""), error = null, onenter = null, ontype = null, label = "Query",
        placeholder = "assignee = me and not state = Done" } = $props();

  const DAYS = [["today", ""], ["-7d", "7 days ago"], ["-30d", "30 days ago"], ["+7d", "in 7 days"]];

  const list = $props.id();
  let input = $state(null);
  let mirror = $state(null);
  let focused = $state(false);
  let caret = $state(untrack(() => value.length));
  let active = $state(0);
  let chose = $state(false);
  let closed = $state(false);
  let entered = $state(false);

  let local = $derived.by(() => {
    try { parse(value); return null; } catch (err) { return err; }
  });
  let problem = $derived.by(() => {
    if (local && (entered || error || caret < local.pos || caret > local.end)) {
      return { message: local.message, span: [local.pos, local.end] };
    }
    if (!local && error) return { message: error.message, span: spanOf(value, error.span) };
    return null;
  });

  let at = $derived(complete(value, caret));
  $effect(() => { if (focused && at.want === "value") ensure(at.field); });

  let offers = $derived.by(() => {
    const { want, field, prefix = "", depth } = at;
    let all = [];
    if (want === "field") {
      all = FIELDS.map((f) => ({ label: f, insert: `${f} ` }));
      all.push({ label: "not", insert: "not " }, { label: "(", insert: "(" });
    } else if (want === "op") {
      all = FIELD[field].ops.map((op) => ({ label: op, insert: op.endsWith("in") ? `${op} (` : `${op} ` }));
    } else if (want === "value") {
      const tail = at.inList ? "" : " ";
      const vals = FIELD[field].day
        ? [...DAYS.map(([token, note]) => ({ token, note })), ...(FIELD[field].nullable ? [{ token: "none" }] : [])]
        : values(field).map((v) => ({ token: v.token,
          note: field === "priority" ? v.label.split(" · ")[1] : v.token === "none" ? "" : v.note }));
      all = vals.map((v) => ({ label: v.token, note: v.note, insert: v.token + tail }));
    } else if (want === "open") {
      all = [{ label: "(", insert: "(" }];
    } else if (want === "next") {
      all = [{ label: ",", insert: ", " }, { label: ")", insert: ") " }];
    } else if (want === "joiner") {
      all = [{ label: "and", insert: "and " }, { label: "or", insert: "or " }];
      if (depth > 0) all.push({ label: ")", insert: ") " });
    }
    const p = prefix.toLowerCase().replace(/^["']/, "");
    const name = (o) => o.label.toLowerCase().replace(/^"/, "");
    const anywhere = want === "value";
    const hit = (o) => name(o).startsWith(p) ? 0
      : anywhere && (name(o).includes(p) || (p.length > 1 && (o.note || "").toLowerCase().includes(p))) ? 1
      : 2;
    return all.map((o) => [hit(o), o]).filter(([h]) => h < 2)
      .sort((a, b) => a[0] - b[0]).map(([, o]) => o).slice(0, 8);
  });
  let open = $derived(focused && !closed && (offers.length > 0 || !!problem));

  let place = $state({ left: 0, top: 0, width: 0 });
  function measure() {
    const r = input?.getBoundingClientRect();
    if (r) place = { left: r.left, top: r.bottom + 4, width: Math.max(r.width, 280) };
  }

  function sync() {
    caret = input.selectionStart ?? value.length;
    if (mirror) mirror.scrollLeft = input.scrollLeft;
  }

  function typed() {
    ontype?.();
    closed = false;
    entered = false;
    active = 0;
    chose = false;
    sync();
    measure();
  }

  function take(o) {
    ontype?.();
    const end = caret;
    value = value.slice(0, at.from) + o.insert + value.slice(end).replace(/^ /, "");
    const to = at.from + o.insert.length;
    active = 0;
    chose = false;
    queueMicrotask(() => { input.focus(); input.setSelectionRange(to, to); sync(); });
  }

  function key(e) {
    const listed = open && offers.length;
    if (listed && (e.key === "Tab" || (e.key === "Enter" && chose))) {
      e.preventDefault();
      take(offers[active]);
    } else if (e.key === "Enter") {
      e.preventDefault();
      entered = true;
      closed = false;
      if (!local) onenter?.(value);
    } else if (e.key === "ArrowDown" && listed) {
      e.preventDefault();
      active = chose ? (active + 1) % offers.length : 0;
      chose = true;
    } else if (e.key === "ArrowUp" && listed) {
      e.preventDefault();
      active = (active - 1 + offers.length) % offers.length;
      chose = true;
    } else if (e.key === "Escape" && open) {
      e.stopPropagation();
      closed = true;
    }
  }

  let cut = $derived(problem?.span
    ? [value.slice(0, problem.span[0]), value.slice(...problem.span) || " ", value.slice(problem.span[1])] : null);
  $effect(() => { if (error) { closed = false; measure(); } });
</script>

<div class="query-box" class:bad={!!problem}>
  {#if cut}
    <div class="query-mirror" aria-hidden="true" bind:this={mirror}>{cut[0]}<mark>{cut[1]}</mark>{cut[2]}</div>
  {/if}
  <input class="input" bind:this={input} bind:value aria-label={label} {placeholder}
         spellcheck="false" autocomplete="off" title={problem?.message || null}
         aria-invalid={!!problem} role="combobox" aria-controls={list} aria-expanded={open}
         aria-autocomplete="list" aria-describedby={open && problem ? `${list}-problem` : null}
         aria-activedescendant={open && chose && offers[active] ? `${list}-${active}` : null}
         oninput={typed} onkeydown={key} onclick={sync} onkeyup={sync} onscroll={sync}
         onfocus={() => { focused = true; measure(); sync(); }}
         onblur={() => setTimeout(() => {
           focused = document.activeElement === input;
           if (mirror) mirror.scrollLeft = input.scrollLeft;
         }, 120)} />
</div>

{#if open}
  <div class="query-offers" id={list} role="listbox"
       style="left:{place.left}px;top:{place.top}px;width:{place.width}px">
    {#if problem}<div class="query-error" id="{list}-problem">{problem.message}</div>{/if}
    {#each offers as o, i}
      <button class="search-suggestion" class:on={i === active && chose} id="{list}-{i}" role="option"
              aria-selected={i === active && chose}
              onmousedown={(e) => { e.preventDefault(); take(o); }}>
        <span class="ident">{o.label}</span>
        {#if o.note}<span class="title">{o.note}</span>{/if}
      </button>
    {/each}
  </div>
{/if}
