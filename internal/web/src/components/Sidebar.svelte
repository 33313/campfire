<script>
  import Icon from "./Icon.svelte";
  import Avatar from "./Avatar.svelte";
  import TeamMark from "./TeamMark.svelte";
  import Mark from "./Mark.svelte";
  import Wordmark from "./Wordmark.svelte";
  import { NAV } from "../lib/icons.js";
  import { app, toggleView, refreshBacklogCount, reloadViews } from "../lib/state.svelte.js";
  import { stream, onNotify } from "../lib/stream.svelte.js";
  import { route, navigate } from "../lib/router.svelte.js";
  import { failure, modals } from "../lib/ui.svelte.js";
  import { api } from "../lib/api.js";
  import { useView, saveNewView, canEditView } from "../lib/views.js";
  import ViewMenu from "./ViewMenu.svelte";
  import { newTeam } from "../lib/teams.js";

  let team = $derived(app.team || app.teams[0]);
  let teamId = $derived(team ? team.teamId || team.id : null);
  let known = $derived(app.allTeams.find((t) => t.id === teamId));

  const NAV_ITEMS = $derived(teamId ? [
    { icon: "board", label: "Board", href: `/t/${teamId}/board` },
    { icon: "backlog", label: "Backlog", href: `/t/${teamId}/backlog`, count: app.backlogCount },
    { icon: "buckets", label: "Buckets", href: "/buckets" },
    { icon: "log", label: "Log", href: "/log" },
  ] : []);

  const current = (...paths) => (paths.includes(route.path) ? "page" : null);

  const mine = (n) => !!app.team && n.teamId === app.team.id;
  $effect(() => onNotify(refreshBacklogCount, mine));
  $effect(() => onNotify(() => reloadViews().catch(() => {}),
    (n) => mine(n) && n.kind.startsWith("saved_view.")));

  $effect(() => {
    const id = +route.search.get("view");
    if (!id || !app.views.some((v) => v.id === id)) return;
    toggleView(id, true);
    navigate(route.path, true);
  });

  let viewMenu = $state(null);
  function openViewMenu(e, view) {
    if (!canEditView(view)) return;
    e.preventDefault();
    const r = e.currentTarget.getBoundingClientRect();
    viewMenu = { view, x: e.clientX || r.left + 16, y: e.clientY || r.bottom };
  }

  let open = $state(false);
  let menu = $state(null);

  $effect(() => {
    if (!open) return;
    const away = (e) => { if (!menu?.contains(e.target)) open = false; };
    addEventListener("pointerdown", away, true);
    return () => removeEventListener("pointerdown", away, true);
  });

  function choose(id) {
    open = false;
    navigate(`/t/${id}/board`);
  }

  async function createTeam() {
    open = false;
    await newTeam().catch(failure);
  }

</script>

<aside class="sidebar" inert={modals.length > 0}>
  <div class="sidebar-head">
    <div class="brand" title={stream.status === "live" ? "Live" : stream.status}>
      {#key stream.beat}
        <Mark size={24} lit={stream.status === "live"} crackle={stream.beat > 0} />
      {/key}
      <Wordmark height={16} />
    </div>
    <div class="team-menu" bind:this={menu}>
      <button class="team-switch" class:on={open} aria-expanded={open} aria-haspopup="menu"
              onclick={() => (open = !open)}
              onkeydown={(e) => e.key === "Escape" && (open = false)}>
        <TeamMark team={known} size={22} showCode={false} />
        <span class="team-name">{known ? known.name : "No team yet"}</span>
        <Icon body={NAV.chevron} size={11} color="var(--faint)" />
      </button>
      {#if open}
        <div class="team-list" role="menu" aria-label="Teams">
          {#each app.allTeams as t}
            <button class="team-option" class:on={t.id === teamId} role="menuitemradio"
                    aria-checked={t.id === teamId} onclick={() => choose(t.id)}>
              <TeamMark team={t} size={22} showCode={false} />
              <span class="team-name">{t.name}</span>
              <span class="note">
                {app.teams.some((m) => m.teamId === t.id) ? "member" : "read only"}
              </span>
            </button>
          {:else}
            <p class="explain" style="margin:0;padding:8px 9px">
              {app.user.isAdmin
                ? "No teams yet."
                : "You are not in a team."}
            </p>
          {/each}
          {#if app.user.isAdmin}
            <button class="team-option" role="menuitem" onclick={createTeam}>
              <Icon body={NAV.plus} size={11} />
              <span class="team-name">New team</span>
            </button>
          {/if}
        </div>
      {/if}
    </div>
  </div>

  {#if teamId}
    <nav class="nav">
      {#each NAV_ITEMS as item}
        <a class="nav-item" class:on={route.path === item.href} aria-current={current(item.href)} href={item.href}>
          <Icon body={NAV[item.icon]} size={15} />
          <span class="label">{item.label}</span>
          {#if item.count > 0}<span class="count">{item.count}</span>{/if}
        </a>
      {/each}
    </nav>

    <div class="nav">
      <div class="nav-section">
        <span class="field-label">Views</span>
        <span style="margin-left:auto"></span>
        {#if app.viewsOn.length > 1}
          <button class="btn quiet small" style="height:18px;padding:0 4px;font-size:11px"
                  onclick={() => app.viewsOn.forEach((id) => toggleView(id, false))}>All off</button>
        {/if}
        <button class="btn quiet small" title="New view" aria-label="New view"
                style="height:18px;padding:0 4px" onclick={() => saveNewView(teamId, "")}>
          <Icon body={NAV.plus} size={11} />
        </button>
      </div>
      {#each app.views as v}
        {@const gone = v.missing || []}
        {@const lit = app.viewsOn.includes(v.id)}
        <div class="view-row">
          <button class="nav-item view-switch" class:lit aria-pressed={lit} onclick={() => useView(v)}
                  oncontextmenu={(e) => openViewMenu(e, v)}>
            <Icon body={NAV.view} size={13} />
            <span class="label">{v.name}</span>
            {#if gone.length}
              <span class="count" style="color:var(--alert)" title="Refers to something deleted: {gone.join(', ')}">!</span>
            {/if}
            {#if lit}<span class="count" aria-hidden="true">on</span>{/if}
          </button>
          {#if canEditView(v)}
            <button class="btn quiet view-more" title="Edit or delete" aria-label="Edit or delete {v.name}"
                    aria-haspopup="menu" onclick={(e) => openViewMenu(e, v)}>
              <Icon body={NAV.more} size={13} stroke={2} />
            </button>
          {/if}
        </div>
      {/each}
    </div>
    {#if viewMenu}
      <ViewMenu view={viewMenu.view} x={viewMenu.x} y={viewMenu.y} onclose={() => (viewMenu = null)} />
    {/if}
  {/if}

  <div class="sidebar-foot">
    {#if teamId}
      <a class="nav-item"
         class:on={[`/t/${teamId}/profile`, `/t/${teamId}/settings`].includes(route.path)}
         aria-current={current(`/t/${teamId}/profile`, `/t/${teamId}/settings`)}
         href="/t/{teamId}/profile">
        <Icon body={NAV.team} size={15} />
        <span class="label">Team</span>
      </a>
    {/if}
    <a class="nav-item" class:on={route.path === "/docs"} aria-current={current("/docs")} href="/docs">
      <Icon body={NAV.docs} size={15} />
      <span class="label">Documentation</span>
    </a>
    {#if app.user.isAdmin}
      <a class="nav-item" class:on={route.path === "/admin"} aria-current={current("/admin")} href="/admin">
        <Icon body={NAV.admin} size={15} />
        <span class="label">Administration</span>
      </a>
    {/if}
    <div class="whoami">
      <a class="who-link" href="/users/{app.user.username}">
        <Avatar name={app.user.username} size="big" />
        <span class="who">
          <b>{app.user.username}</b>
          <small>{app.user.isAdmin ? "Instance administrator" : "Member"}</small>
        </span>
      </a>
      <button class="btn quiet small" title="Sign out" aria-label="Sign out" style="padding:0 5px"
              onclick={async () => { await api.signOut().catch(() => {}); location.href = "/"; }}>
        <Icon body={NAV.signout} size={13} />
      </button>
    </div>
  </div>
</aside>
