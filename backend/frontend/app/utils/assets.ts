import { getAsset, isAsset, putAsset } from "~/engine";

// Assets gives pictures and songs an address the browser can load. They come from this browser, or from the server when
// the project was made somewhere else.
export class Assets {
  // online is the id of the project on the server.
  online = "";

  private urls = new Map<string, string>();
  private loading = new Map<string, Promise<Blob | null>>();

  // keep is whether files from the server are stored in this browser, for editing. onLoad is called after each one.
  constructor(private keep: boolean, private onLoad: () => void) {}

  // resolve returns the address of a picture, or null until it is loaded.
  resolve = (ref: string): string | null => {
    if (!isAsset(ref)) return ref;
    const url = this.urls.get(ref);
    if (url) return url;
    void this.load(ref);
    return null;
  };

  load(ref: string): Promise<Blob | null> {
    let loading = this.loading.get(ref);
    if (!loading) {
      loading = this.fetch(ref);
      this.loading.set(ref, loading);
    }
    return loading;
  }

  async loadAll(refs: string[]) {
    await Promise.all(refs.map((ref) => this.load(ref)));
  }

  private async fetch(ref: string): Promise<Blob | null> {
    let blob: Blob | null = (await getAsset(ref).catch(() => null)) ?? null;
    if (!blob && this.online) {
      blob = await $fetch<Blob>(assetURL(this.online, ref), { responseType: "blob" }).catch(() => null);
      if (blob && this.keep) await putAsset(ref, blob).catch(() => {});
    }
    if (!blob) {
      console.warn(`The file ${ref} is missing`);
      return null;
    }
    this.urls.set(ref, URL.createObjectURL(blob));
    this.onLoad();
    return blob;
  }

  close() {
    this.urls.forEach((url) => URL.revokeObjectURL(url));
    this.urls.clear();
    this.loading.clear();
  }
}
