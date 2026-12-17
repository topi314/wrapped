import { cleanAssets, deleteEntry, getAsset, listEntries, loadEntry, normalizeProject, projectAssets, saveEntry } from "~/engine";
import type { Entry, Project } from "~/engine";

// SaveState is how the server's version relates to this one. local means that it was never saved online.
export type SaveState = "local" | "saved" | "saving" | "waiting" | "failed" | "conflict";

// How many changes can be undone.
const HISTORY = 100;

const clone = <T>(value: T): T => JSON.parse(JSON.stringify(value));

// createEntry stores a new project in this browser and returns its key.
export async function createEntry(project: Project): Promise<string> {
  const key = `local-${crypto.randomUUID()}`;
  await saveEntry({ key, project: clone(project), changedAt: Date.now() });
  return key;
}

// removeEntry deletes a project from this browser, and from the server when it is there.
export async function removeEntry(entry: Entry) {
  if (entry.online) {
    await api.remove(entry.online.id, entry.online.token).catch((error) => {
      // It may be gone already.
      if (errorStatus(error) !== 404) throw error;
    });
  }
  await deleteEntry(entry.key);
  await cleanAssets();
}

// renameEntry changes the name of a project from the start page. Online it is saved right away. When that doesn't work,
// the editor saves it the next time, merged with what changed elsewhere.
export async function renameEntry(entry: Entry, title: string) {
  const project = { ...clone(entry.project), title: title.trim().slice(0, 120) };
  let changed: Entry = { ...entry, project, changedAt: Date.now() };
  if (entry.online) {
    try {
      const { id, token, version } = entry.online;
      const saved = await api.save(id, token, version, project);
      changed = { ...changed, dirty: false, online: { ...entry.online, version: saved.version, base: clone(project) }, unpublished: !!entry.online.publishedAt };
    } catch {
      changed = { ...changed, dirty: true, unpublished: !!entry.online.publishedAt };
    }
  }
  await saveEntry(clone(changed));
}

export async function loadEntries(): Promise<Entry[]> {
  return (await listEntries()).map((entry) => ({ ...entry, project: normalizeProject(entry.project) }));
}

// useEditor holds the project that is being edited. It remembers every change for undo and in this browser, and online
// once the project was saved there.
export function useEditor() {
  const project = ref<Project | null>(null);
  const entry = shallowRef<Entry | null>(null);
  const saveState = ref<SaveState>("local");
  const problem = ref("");
  const canUndo = ref(false);
  const canRedo = ref(false);
  // storing is true from a change until it is in this browser, for the save indicator.
  const storing = ref(false);
  const toast = useToast();

  // history has the states of the project as JSON, at is the current one.
  let history: string[] = [];
  let at = -1;
  let commitTimer = 0;
  let onlineTimer = 0;
  let working: Promise<unknown> = Promise.resolve();
  // live is the connection that hears about changes made elsewhere.
  let live: AbortController | null = null;

  // inTurn does one thing with the server after another.
  function inTurn<T>(run: () => Promise<T>): Promise<T> {
    const next = working.then(run, run);
    working = next.catch(() => {});
    return next;
  }

  async function patch(change: Partial<Entry>) {
    entry.value = { ...entry.value!, ...change };
    await saveEntry(clone(entry.value));
  }

  function start(found: Entry) {
    entry.value = found;
    project.value = normalizeProject(found.project);
    history = [JSON.stringify(project.value)];
    at = 0;
    updateHistory();
    saveState.value = !found.online ? "local" : found.dirty ? "waiting" : "saved";
  }

  // open loads a project of this browser, or one from its edit link when there is a token.
  async function open(key: string, token: string) {
    const found = await loadEntry(key);
    const online = token ? { version: 0, publishedAt: null, assets: [], ...found?.online, id: key, token } : found?.online;
    if (!online) {
      if (!found) {
        throw new Error("This wrapped isn't in this browser. To open it here, use its full edit link or a project file.");
      }
      start(found);
      return;
    }

    let server: OnlineProject;
    try {
      server = await api.get(online.id, online.token);
    } catch (error) {
      if (!found) throw error;
      // It can still be edited here.
      start(found);
      saveState.value = "failed";
      problem.value = errorMessage(error);
      return;
    }
    const publishedAt = server.published_at;
    const same = server.version === online.version;
    if (found?.dirty) {
      start({ ...found, online: { ...online, publishedAt } });
      if (same) saveSoon();
      // Without the version it started from there is nothing to merge with, so the user picks one.
      else if (online.base) await inTurn(() => merge(server));
      else saveState.value = "conflict";
      listen();
      return;
    }
    const draft = normalizeProject(server.draft);
    start({
      key,
      thumb: found?.thumb,
      project: draft,
      changedAt: same && found ? found.changedAt : Date.now(),
      dirty: false,
      unpublished: same ? found?.unpublished : !!publishedAt,
      // What the server's version uses is there already.
      online: { ...online, version: server.version, publishedAt, assets: projectAssets(draft), base: clone(draft) },
    });
    await patch({ project: project.value! });
    listen();
  }

  // listen hears about every change of the project on the server, from AIs or other tabs, and takes it in. It connects
  // again when the connection breaks.
  function listen() {
    const online = entry.value?.online;
    if (!online || live) return;
    const controller = new AbortController();
    live = controller;
    void (async () => {
      let wait = 1000;
      while (!controller.signal.aborted) {
        try {
          const res = await api.events(online.id, online.token, controller.signal);
          if (res.status === 404) {
            gone();
            return;
          }
          if (!res.ok || !res.body) throw new Error(`events answered ${res.status}`);
          wait = 1000;
          const reader = res.body.pipeThrough(new TextDecoderStream()).getReader();
          let buffer = "";
          for (;;) {
            const { value, done } = await reader.read();
            if (done) break;
            buffer += value;
            for (let end = buffer.indexOf("\n\n"); end >= 0; end = buffer.indexOf("\n\n")) {
              const data = buffer.slice(0, end).split("\n").filter((line) => line.startsWith("data: ")).map((line) => line.slice(6)).join("\n");
              buffer = buffer.slice(end + 2);
              if (data) heard(JSON.parse(data));
            }
          }
        } catch {
          if (controller.signal.aborted) return;
        }
        await new Promise((resolve) => setTimeout(resolve, wait));
        wait = Math.min(wait * 2, 30_000);
      }
    })();
  }

  function heard(event: { version: number; deleted?: boolean }) {
    if (event.deleted) {
      gone();
      return;
    }
    if (event.version > (entry.value?.online?.version ?? 0)) void pull().catch(() => {});
  }

  function gone() {
    live?.abort();
    saveState.value = "failed";
    problem.value = "This wrapped was deleted somewhere else. It is still here, and you can export it as a file.";
  }

  // pull takes in the newest version of the server.
  function pull() {
    return inTurn(async () => {
      const online = entry.value?.online;
      if (!online) return;
      await merge(await api.get(online.id, online.token));
    });
  }

  // merge combines a newer version of the server with what changed here since. Run it in turn.
  async function merge(server: OnlineProject, later = true) {
    const online = entry.value!.online!;
    if (server.version <= online.version) return;
    commit();
    const theirs = normalizeProject(server.draft);
    const clashes: string[] = [];
    const merged = entry.value!.dirty && online.base ? normalizeProject(merge3(online.base, project.value!, theirs, clashes)) : theirs;
    project.value = merged;
    // Undo goes back to before it.
    const state = JSON.stringify(merged);
    if (state !== history[at]) {
      history = [...history.slice(0, at + 1), state].slice(-HISTORY);
      at = history.length - 1;
      updateHistory();
    }
    const dirty = state !== JSON.stringify(theirs);
    await patch({
      project: merged, dirty, changedAt: Date.now(), unpublished: !!server.published_at,
      online: { ...online, version: server.version, publishedAt: server.published_at, base: clone(theirs), assets: [...new Set([...online.assets, ...projectAssets(theirs)])] },
    });
    if (clashes.length) {
      toast.add({ title: "Changed here and elsewhere at once", description: "Where both changed the same thing, your change was kept.", color: "warning" });
    }
    if (saveState.value !== "conflict") saveState.value = dirty ? "waiting" : "saved";
    if (dirty && later) saveSoon();
  }

  function updateHistory() {
    canUndo.value = at > 0;
    canRedo.value = at < history.length - 1;
  }

  // commit remembers the current state, if something changed.
  function commit() {
    clearTimeout(commitTimer);
    if (!project.value || !entry.value) return;
    const state = JSON.stringify(project.value);
    if (state === history[at]) {
      storing.value = false;
      return;
    }
    history = [...history.slice(0, at + 1), state].slice(-HISTORY);
    at = history.length - 1;
    changed();
  }

  function changed() {
    updateHistory();
    const online = entry.value!.online;
    patch({ project: project.value!, changedAt: Date.now(), dirty: !!online, unpublished: !!online?.publishedAt }).catch((error) => {
      problem.value = `Your changes couldn't be stored in this browser: ${errorMessage(error)}`;
    }).finally(() => (storing.value = false));
    if (online && saveState.value !== "conflict") {
      saveState.value = "waiting";
      saveSoon();
    }
  }

  function step(by: number) {
    commit();
    const state = history[at + by];
    if (!state) return;
    at += by;
    project.value = JSON.parse(state);
    changed();
  }

  function saveSoon() {
    clearTimeout(onlineTimer);
    onlineTimer = window.setTimeout(() => void saveOnline().catch(() => {}), 2000);
  }

  // upload sends the files that aren't on the server yet.
  async function upload(refs: string[]) {
    for (const ref of refs) {
      const online = entry.value!.online!;
      if (online.assets.includes(ref)) continue;
      const blob = await getAsset(ref);
      // Without it here, it was uploaded from another browser.
      if (blob) await api.upload(online.id, online.token, ref, blob);
      await patch({ online: { ...entry.value!.online!, assets: [...entry.value!.online!.assets, ref] } });
    }
  }

  // saveOnline saves the project on the server. The first time that creates it there, and gives it another key.
  function saveOnline(): Promise<void> {
    return inTurn(async () => {
      commit();
      clearTimeout(onlineTimer);
      if (saveState.value === "conflict") throw new Error("This wrapped was changed somewhere else. Choose which version to keep first.");
      if (!entry.value || (entry.value.online && !entry.value.dirty)) return;
      saveState.value = "saving";
      problem.value = "";
      try {
        if (!entry.value.online) {
          const draft = clone(project.value!);
          const { id, token, version } = await api.create(draft);
          const old = entry.value.key;
          // Remembered right away, so the link isn't lost when an upload fails.
          await patch({ key: id, dirty: true, online: { id, token, version, publishedAt: null, assets: [] } });
          await deleteEntry(old);
          listen();
        }
        // When it was changed elsewhere meanwhile, both are merged and saved again.
        for (let attempt = 1; ; attempt++) {
          const draft = clone(project.value!);
          const sent = JSON.stringify(draft);
          await upload(projectAssets(draft));
          const { id, token, version: seen } = entry.value.online!;
          try {
            const { version } = await api.save(id, token, seen, draft);
            const dirty = JSON.stringify(project.value) !== sent;
            await patch({ dirty, online: { ...entry.value.online!, version, base: clone(draft) } });
            saveState.value = dirty ? "waiting" : "saved";
            if (dirty) saveSoon();
            break;
          } catch (error) {
            if (errorStatus(error) !== 409 || !entry.value.online!.base || attempt >= 3) throw error;
            await merge(await api.get(id, token), false);
            if (!entry.value.dirty) break;
          }
        }
      } catch (error) {
        saveState.value = errorStatus(error) === 409 ? "conflict" : "failed";
        problem.value = errorMessage(error);
        throw error;
      }
    });
  }

  // solve ends a conflict with one of the two versions.
  async function solve(mine: boolean) {
    const online = entry.value!.online!;
    const server = await api.get(online.id, online.token);
    problem.value = "";
    if (mine) {
      await patch({ dirty: true, online: { ...online, version: server.version } });
      saveState.value = "waiting";
      await saveOnline();
      return;
    }
    project.value = normalizeProject(server.draft);
    // Undo still gets the own version back.
    history = [...history.slice(0, at + 1), JSON.stringify(project.value)].slice(-HISTORY);
    at = history.length - 1;
    updateHistory();
    await patch({
      project: project.value, dirty: false, changedAt: Date.now(), unpublished: !!server.published_at,
      online: { ...online, version: server.version, publishedAt: server.published_at, base: normalizeProject(server.draft) },
    });
    saveState.value = "saved";
  }

  // publish shows the current version to everybody with the link. poster is a JPEG in base64.
  async function publish(poster: string) {
    await saveOnline();
    await inTurn(async () => {
      const { id, token, version } = entry.value!.online!;
      const { published_at } = await api.publish(id, token, version, poster);
      await patch({ unpublished: !!entry.value!.dirty, online: { ...entry.value!.online!, publishedAt: published_at } });
    });
  }

  async function unpublish() {
    await inTurn(async () => {
      const { id, token } = entry.value!.online!;
      await api.unpublish(id, token);
      await patch({ unpublished: false, online: { ...entry.value!.online!, publishedAt: null } });
    });
  }

  watch(project, () => {
    clearTimeout(commitTimer);
    storing.value = true;
    commitTimer = window.setTimeout(commit, 400);
  }, { deep: true });

  const beforeUnload = (event: BeforeUnloadEvent) => {
    commit();
    if (saveState.value === "saving") event.preventDefault();
  };
  window.addEventListener("beforeunload", beforeUnload);
  onScopeDispose(() => {
    live?.abort();
    commit();
    window.removeEventListener("beforeunload", beforeUnload);
    if (saveState.value === "waiting") void saveOnline().catch(() => {});
  });

  return { project, entry, saveState, storing, problem, canUndo, canRedo, open, patch, undo: () => step(-1), redo: () => step(1), saveOnline, solve, publish, unpublish };
}
