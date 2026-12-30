<script>

  import { api, ApiError, forget, onSessionEnd } from "./lib/api.js";
  import { app, reloadContext, followTeam, setIconSets } from "./lib/state.svelte.js";
  import { route, navigate } from "./lib/router.svelte.js";
  import { stream, openStream, closeStream, configure } from "./lib/stream.svelte.js";
  import { applyTheme, currentTheme, loadThemes, themeState } from "./lib/themes.svelte.js";
  import { createItem } from "./lib/create.js";
  import { IDENTIFIER } from "./lib/identifier.js";
  import { forgetPlaces } from "./lib/places.js";
  import { applyTab, nameTab } from "./lib/tab.svelte.js";
  import { failure, modals, openModal } from "./lib/ui.svelte.js";
  import QuickMenu from "./dialogs/QuickMenu.svelte";

  import Sidebar from "./components/Sidebar.svelte";
  import Mark from "./components/Mark.svelte";
  import Modals from "./components/Modals.svelte";
  import Toasts from "./components/Toasts.svelte";
  import Uploads from "./components/Uploads.svelte";
  import ErrorPanel from "./components/ErrorPanel.svelte";
  import Redeem from "./routes/Redeem.svelte";
  import SignIn from "./routes/SignIn.svelte";
  import Board from "./routes/Board.svelte";
  import Backlog from "./routes/Backlog.svelte";
  import Item from "./routes/Item.svelte";
  import Buckets from "./routes/Buckets.svelte";
  import Log from "./routes/Log.svelte";
  import TeamSettings from "./routes/TeamSettings.svelte";
  import TeamProfile from "./routes/TeamProfile.svelte";
  import Account from "./routes/Account.svelte";
  import Profile from "./routes/Profile.svelte";
  import LazyScreen from "./components/LazyScreen.svelte";

  const Admin = () => import("./routes/Admin.svelte");
  const Docs = () => import("./routes/Docs.svelte");

  let booted = $state(false);
  let bootError = $state(null);
  let needsBootstrap = $state(false);
  let resume = $state.raw(null);

  async function boot() {
    bootError = null;
    try {
      const instance = await api.getInstance();
      configure(instance.hiddenTabGrace);
      app.imageMaxSize = instance.imageMaxSize;
      app.videoMaxSize = instance.videoMaxSize;
      app.appearance = instance.appearance;
      setIconSets(instance.iconSets);
      if (instance.needsBootstrap) {
        needsBootstrap = true;
        booted = true;
        return;
      }
      try {
        const session = await api.getSession();
        app.user = session.user;
        onSessionEnd(signInAgain);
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

  function signInAgain() {
    closeStream();
    document.activeElement?.blur();
    return new Promise((resolve) => { resume = resolve; });
  }

  async function afterSignIn() {
    const arrived = route.path.startsWith("/invite/") ? "/" : route.path;
    if (resume && (await api.getSession()).user.id !== app.user.id) {
      location.assign(arrived);
      return;
    }
    needsBootstrap = false;
    forget();
    if (!resume) forgetPlaces();
    onSessionEnd(signInAgain);
    openStream();
    await reloadContext(resume ? app.team?.id : undefined);
    await loadThemes().catch(() => {});
    if (arrived !== route.path) navigate(arrived, true);
    resume?.();
    resume = null;
  }

  boot();
  $effect(() => { if (themeState.personal) applyTheme(currentTheme()); });
  $effect(() => applyTab(app.appearance));

  async function quickKey(e) {
    if ((!e.ctrlKey && !e.metaKey) || e.altKey || e.shiftKey || e.key.toLowerCase() !== "k"
        || !booted || !app.user || modals.length) return;
    e.preventDefault();
    const team = app.team;
    const pick = await openModal(QuickMenu, { team, admin: app.user.isAdmin, username: app.user.username });
    if (pick?.path) navigate(pick.path);
    else if (pick?.kind && team) {
      try {
        await createItem({ team, states: await api.listWorkStates(team.id), kind: pick.kind, reload: () => {} });
      } catch (err) { failure(err); }
    }
  }

  $effect(() => followTeam(+(route.path.match(/^\/t\/(\d+)\//)?.[1] || 0)));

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
    if (path === "/admin") return { c: LazyScreen, p: { source: Admin } };
    if (path === "/account") return { c: Account, p: {} };
    if (path === "/docs") return { c: LazyScreen, p: { source: Docs } };
    if ((m = path.match(/^\/users\/([^/]+)$/))) {
      return { c: Profile, p: { username: decodeURIComponent(m[1]) } };
    }
    if ((m = path.match(/^\/bucket\/(\d+)$/))) return { c: Item, p: { bucketId: +m[1] } };
    if (IDENTIFIER.test(path.slice(1))) return { c: Item, p: { identifier: path.slice(1) } };
    return null;
  });
  let lost = $derived(!screen && route.path !== "/");
  let invited = $derived(route.path.startsWith("/invite/"));
  nameTab(() => booted && app.user && lost && !invited && "Page not found");
</script>

<svelte:window onkeydown={quickKey} onkeydowncapture={(e) => { if (resume) e.stopPropagation(); }} />

{#if !booted}
  <div class="signin"><div class="loader" role="status" aria-label="Loading">
    <Mark size={32} burning />
  </div></div>
{:else if bootError}
  <ErrorPanel error={bootError} retry={boot} />
{:else if needsBootstrap}
  <SignIn mode="bootstrap" onsignedin={afterSignIn} />
{:else if invited}
  <Redeem token={route.path.slice("/invite/".length)} onsignedin={afterSignIn} />
{:else if !app.user}
  <SignIn onsignedin={afterSignIn} />
{:else}
  {#if resume}<SignIn resuming={app.user.username} onsignedin={afterSignIn} />{/if}
  <div style:display={resume ? "none" : "contents"}>
    <Sidebar />
    <Uploads />
    <div class="main" inert={modals.length > 0}>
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
      {:else if lost}
        <div class="signin">
          <div class="signin-card">
            <h1>Page not found</h1>
            <p class="explain">{route.path}</p>
            <a href="/">Back to the board</a>
          </div>
        </div>
      {/if}
    </div>
    <Modals />
  </div>
{/if}

<Toasts />
