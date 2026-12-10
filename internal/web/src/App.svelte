<script>
  // The client: boot, routing and the shell.

  import { api, ApiError, forget } from "./lib/api.js";
  import { app, reloadContext, followTeam, setIconSets } from "./lib/state.svelte.js";
  import { route, navigate } from "./lib/router.svelte.js";
  import { stream, openStream, configure } from "./lib/stream.svelte.js";
  import { applyTheme, currentTheme, loadThemes, themeState } from "./lib/themes.svelte.js";
  import { createItem } from "./lib/create.js";
  import { applyTab } from "./lib/tab.js";
  import { failure, modals, openModal } from "./lib/ui.svelte.js";
  import QuickMenu from "./dialogs/QuickMenu.svelte";

  import Sidebar from "./components/Sidebar.svelte";
  import Mark from "./components/Mark.svelte";
  import Modals from "./components/Modals.svelte";
  import Toasts from "./components/Toasts.svelte";
  import ErrorPanel from "./components/ErrorPanel.svelte";
  import SignIn from "./routes/SignIn.svelte";
  import Board from "./routes/Board.svelte";
  import Backlog from "./routes/Backlog.svelte";
  import Item from "./routes/Item.svelte";
  import Buckets from "./routes/Buckets.svelte";
  import Log from "./routes/Log.svelte";
  import TeamSettings from "./routes/TeamSettings.svelte";
  import TeamProfile from "./routes/TeamProfile.svelte";
  import Admin from "./routes/Admin.svelte";
  import Account from "./routes/Account.svelte";
  import Profile from "./routes/Profile.svelte";
  import Docs from "./routes/Docs.svelte";

  const IDENTIFIER = /^\/([A-Za-z][A-Za-z0-9]*-\d+)$/;

  let booted = $state(false);
  let bootError = $state(null);
  let needsBootstrap = $state(false);

  async function boot() {
    bootError = null;
    try {
      const instance = await api.getInstance();
      configure(instance.hiddenTabGrace);
      app.imageMaxSize = instance.imageMaxSize;
      app.appearance = instance.appearance;
      themeState.instance = instance.theme;
      setIconSets(instance.iconSets);
      if (instance.needsBootstrap) {
        needsBootstrap = true;
        booted = true;
        return;
      }
      try {
        // Subscribe first, then fetch. Fetching first leaves a window in which
        // changes are silently lost.
        const session = await api.getSession();
        app.user = session.user;
        openStream();
        await reloadContext();
        await loadThemes().catch(() => {});
      } catch (err) {
        if (!(err instanceof ApiError) || err.status !== 401) throw err;
        app.user = null;
      }
      booted = true;
    } catch (err) {
      bootError = err;
      booted = true;
    }
  }

  async function afterSignIn() {
    needsBootstrap = false;
    forget(); // what an earlier account was shown is not this one's to see
    openStream();
    await reloadContext();
    await loadThemes().catch(() => {});
    navigate("/", true);
  }

  boot();
  $effect(() => applyTheme(currentTheme()));
  $effect(() => applyTab(app.appearance));

  async function quickKey(e) {
    if ((!e.ctrlKey && !e.metaKey) || e.altKey || e.shiftKey || e.key.toLowerCase() !== "k"
        || !booted || !app.user || modals.length) return;
    e.preventDefault();
    const from = document.activeElement;
    const team = app.team;
    const pick = await openModal(QuickMenu, { team, admin: app.user.isAdmin, username: app.user.username });
    if (pick?.path) navigate(pick.path);
    else if (pick?.kind && team) {
      try {
        await createItem({ team, states: await api.listWorkStates(team.id), kind: pick.kind, reload: () => {} });
      } catch (err) { failure(err); }
    }
    if (!pick?.path && from?.isConnected) from.focus();
  }

  // The team in context follows the address. Everything per-team the sidebar
  // draws — the name in the switcher, the views, the backlog count — is read
  // from app.team. An item's screen follows its own team (Item.svelte).
  $effect(() => followTeam(+(route.path.match(/^\/t\/(\d+)\//)?.[1] || 0)));

  // The one address that is a redirect: land on the board of the team in
  // context, or on the bucket index when there is no team yet.
  $effect(() => {
    if (booted && app.user && route.path === "/") {
      navigate(app.team ? `/t/${app.team.id}/board` : "/buckets", true);
    }
  });

  let screen = $derived.by(() => {
    const path = route.path;
    let m;
    if ((m = path.match(/^\/t\/(\d+)\/board$/))) return { c: Board, p: { teamId: +m[1] } };
    if ((m = path.match(/^\/t\/(\d+)\/backlog$/))) return { c: Backlog, p: { teamId: +m[1] } };
    if ((m = path.match(/^\/t\/(\d+)\/settings$/))) return { c: TeamSettings, p: { teamId: +m[1] } };
    if ((m = path.match(/^\/t\/(\d+)\/profile$/))) return { c: TeamProfile, p: { teamId: +m[1] } };
    if (path === "/buckets") return { c: Buckets, p: {} };
    if (path === "/log") return { c: Log, p: {} };
    if (path === "/admin") return { c: Admin, p: {} };
    if (path === "/account") return { c: Account, p: {} };
    if (path === "/docs") return { c: Docs, p: {} };
    // A profile is addressed by name: /users/marta is the link a person hands over.
    if ((m = path.match(/^\/users\/([^/]+)$/))) {
      return { c: Profile, p: { username: decodeURIComponent(m[1]) } };
    }
    // The old /bucket/<id> address: a bucket's detail is the item screen.
    if ((m = path.match(/^\/bucket\/(\d+)$/))) return { c: Item, p: { bucketId: +m[1] } };
    if ((m = path.match(IDENTIFIER))) return { c: Item, p: { identifier: m[1] } };
    return null;
  });
</script>

<svelte:window onkeydown={quickKey} />

{#if !booted}
  <!-- Kindling: the fire, burning, while the client boots. It shows only once
       the boot has taken long enough to be noticed. -->
  <div class="signin"><div class="loader" role="status" aria-label="Loading">
    <Mark size={32} burning />
  </div></div>
{:else if bootError}
  <ErrorPanel error={bootError} retry={boot} />
{:else if needsBootstrap}
  <SignIn mode="bootstrap" onsignedin={afterSignIn} />
{:else if !app.user}
  {#if route.path.startsWith("/invite/")}
    <SignIn mode="redeem" token={route.path.slice("/invite/".length)} onsignedin={afterSignIn} />
  {:else}
    <SignIn onsignedin={afterSignIn} />
  {/if}
{:else}
  <Sidebar />
  <div class="main">
    {#if stream.status === "reconnecting"}
      <div class="banner">
        <span class="pip waiting"></span>
        <span class="grow explain">
          Reconnecting… Live updates resume automatically.
        </span>
      </div>
    {/if}

    {#if screen}
      {@const Screen = screen.c}
      {#key route.path}
        <Screen {...screen.p} />
      {/key}
    {:else if route.path !== "/"}
      <div class="signin">
        <div class="signin-card">
          <h1>Page not found</h1>
          <p class="explain">{route.path}</p>
          <a href="/">Back to the board</a>
        </div>
      </div>
    {/if}
  </div>
{/if}

<Modals />
<Toasts />
