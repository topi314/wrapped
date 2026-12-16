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

  // history has the states of the project as JSON, at is the current one.
  let history: string[] = [];
  let at = -1;
  let commitTimer = 0;
  let onlineTimer = 0;
  let working: Promise<unknown> = Promise.resolve();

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
      else saveState.value = "conflict";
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
      online: { ...online, version: server.version, publishedAt, assets: projectAssets(draft) },
    });
    await patch({ project: project.value! });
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
    if (state === history[at]) return;
    history = [...history.slice(0, at + 1), state].slice(-HISTORY);
    at = history.length - 1;
    changed();
  }

  function changed() {
    updateHistory();
    const online = entry.value!.online;
    patch({ project: project.value!, changedAt: Date.now(), dirty: !!online, unpublished: !!online?.publishedAt }).catch((error) => {
      problem.value = `Your changes couldn't be stored in this browser: ${errorMessage(error)}`;
    });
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
      const draft = clone(project.value!);
      const sent = JSON.stringify(draft);
      saveState.value = "saving";
      problem.value = "";
      try {
        if (!entry.value.online) {
          const { id, token, version } = await api.create(draft);
          const old = entry.value.key;
          // Remembered right away, so the link isn't lost when an upload fails.
          await patch({ key: id, dirty: true, online: { id, token, version, publishedAt: null, assets: [] } });
          await deleteEntry(old);
        }
        await upload(projectAssets(draft));
        const { id, token, version: seen } = entry.value.online!;
        const { version } = await api.save(id, token, seen, draft);
        const dirty = JSON.stringify(project.value) !== sent;
        await patch({ dirty, online: { ...entry.value.online!, version } });
        saveState.value = dirty ? "waiting" : "saved";
        if (dirty) saveSoon();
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
      online: { ...online, version: server.version, publishedAt: server.published_at },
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
    commitTimer = window.setTimeout(commit, 400);
  }, { deep: true });

  const beforeUnload = (event: BeforeUnloadEvent) => {
    commit();
    if (saveState.value === "saving") event.preventDefault();
  };
  window.addEventListener("beforeunload", beforeUnload);
  onScopeDispose(() => {
    commit();
    window.removeEventListener("beforeunload", beforeUnload);
    if (saveState.value === "waiting") void saveOnline().catch(() => {});
  });

  return { project, entry, saveState, problem, canUndo, canRedo, open, patch, undo: () => step(-1), redo: () => step(1), saveOnline, solve, publish, unpublish };
}
