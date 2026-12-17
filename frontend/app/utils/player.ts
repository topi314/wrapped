import { buildSlides, download, exportStatus, exportVideo, loadFont, loadLanguage, Music, projectAssets, Renderer, videoName } from "~/engine";
import type { Project } from "~/engine";

const VOLUME = "wrapped-volume";

// Player shows a project on a canvas, with its music. state is what the page around it shows.
export class Player {
  readonly state = reactive({
    index: 0,
    count: 0,
    time: 0,
    duration: 0,
    playing: false,
    ended: false,
    exporting: false,
    progress: 0,
    status: "",
    volume: 1,
  });

  readonly renderer: Renderer;
  readonly music = new Music();
  readonly assets: Assets;
  project: Project | null = null;

  // since is when playing started, from which time in the video.
  private since = 0;
  private from = 0;
  // musicAt is how far the music is. Jumping around in a shared wrapped doesn't move it.
  private musicAt = 0;
  // jumpedTo is the slide a jump shows with its content in, so playing starts at its beginning.
  private jumpedTo = -1;
  private stopAt = Infinity;
  private queued = false;
  private closed = false;
  private abort: AbortController | null = null;

  private onHide = () => {
    if (document.hidden && !this.state.exporting) this.pause();
  };

  constructor(readonly canvas: HTMLCanvasElement, keepAssets: boolean) {
    this.assets = new Assets(keepAssets, () => this.draw());
    this.renderer = new Renderer(canvas, { resolveImage: this.assets.resolve, onImageLoad: () => this.draw() });
    const volume = Number(localStorage.getItem(VOLUME) ?? 1);
    this.setVolume(volume >= 0 && volume <= 1 ? volume : 1);
    document.addEventListener("visibilitychange", this.onHide);
  }

  // show replaces the project and stays at the slide that is showing.
  show(project: Project) {
    const { index, local } = this.renderer.slideAt(this.state.time);
    const id = this.renderer.slides[index]?.id;
    const nth = this.renderer.slides.slice(0, index).filter((s) => s.id === id).length;
    this.project = project;
    this.music.start = project.music.start;
    this.build();

    const { slides } = this.renderer;
    const same = slides.flatMap((s, i) => (s.id === id ? [i] : []));
    const next = same.length ? same[Math.min(nth, same.length - 1)]! : Math.max(Math.min(index, slides.length - 1), 0);
    this.state.time = this.renderer.startOf(next) + Math.min(local, this.renderer.secondsOf(next) - 0.01);
    if (this.jumpedTo >= 0) this.jumpedTo = next;
    if (this.state.playing) {
      if (slides.length) this.rebase();
      else this.pause();
    }
    void loadLanguage(project.language).then((isNew) => {
      if (isNew && !this.closed) {
        this.build();
        this.draw();
      }
    });
    void loadFont(project.theme.font).then((isNew) => {
      if (isNew && !this.closed) {
        this.renderer.refresh();
        this.draw();
      }
    });
    this.draw();
  }

  private build() {
    const project = this.project!;
    this.renderer.setSlides(buildSlides(project), project.theme, project.transitionSpeed, project.seed);
    this.state.count = this.renderer.slides.length;
    this.state.duration = this.renderer.duration;
  }

  // ready waits until everything the project needs is loaded.
  async ready() {
    const project = this.project!;
    await Promise.all([loadLanguage(project.language), loadFont(project.theme.font), this.assets.loadAll(projectAssets(project)), this.loadMusic()]);
    if (this.closed) return;
    this.build();
    await this.renderer.preload();
    this.renderer.refresh();
    this.draw();
  }

  // loadMusic loads the track of the project. It returns false when that doesn't work.
  async loadMusic(): Promise<boolean> {
    const { source, track, asset, start } = this.project!.music;
    this.music.start = start;
    try {
      if (source === "track") {
        await this.music.load(track, track);
      } else if (source === "custom" && asset) {
        const song = await this.assets.load(asset);
        await this.music.load(asset, song);
        return !!song;
      } else {
        await this.music.load(null, null);
      }
    } catch (error) {
      console.error("Couldn't load the music", error);
      await this.music.load(null, null);
      return false;
    }
    return true;
  }

  setVolume(volume: number) {
    this.state.volume = volume;
    this.music.setVolume(volume);
    localStorage.setItem(VOLUME, String(volume));
  }

  draw() {
    if (this.queued || this.state.exporting || this.closed) return;
    this.queued = true;
    requestAnimationFrame(() => {
      this.queued = false;
      if (!this.state.exporting && !this.closed) this.paint();
    });
  }

  private paint() {
    this.renderer.drawFrame(this.state.time);
    this.state.index = this.renderer.slideAt(this.state.time).index;
  }

  private tick = () => {
    if (!this.state.playing) return;
    this.state.time = this.from + (performance.now() - this.since) / 1000;
    if (this.state.time >= this.renderer.duration) {
      this.finish();
      return;
    }
    if (this.state.time >= this.stopAt) this.pause();
    this.paint();
    if (this.state.playing) requestAnimationFrame(this.tick);
  };

  private finish() {
    this.pause();
    this.state.time = this.renderer.duration - 0.001;
    this.state.ended = true;
    this.draw();
  }

  // rebase lets the running clock go on from the current time, and the music end with the slides.
  private rebase() {
    this.from = this.state.time;
    this.since = performance.now();
    this.music.endIn(this.renderer.duration - this.state.time);
  }

  // play goes on from where it is. With sync the music starts where it belongs to the slides, like in the video.
  play(sync = true) {
    if (this.state.playing || this.state.exporting || !this.renderer.slides.length) return;
    if (this.jumpedTo >= 0) {
      this.state.time = this.renderer.startOf(this.jumpedTo);
    } else if (this.state.time >= this.renderer.duration - 0.05) {
      this.state.time = 0;
      this.musicAt = 0;
    }
    this.jumpedTo = -1;
    if (sync) this.musicAt = this.state.time;
    this.state.playing = true;
    this.state.ended = false;
    this.from = this.state.time;
    this.since = performance.now();
    this.music.play(this.musicAt, this.musicAt + this.renderer.duration - this.state.time);
    requestAnimationFrame(this.tick);
  }

  pause() {
    if (this.state.playing) this.musicAt = this.music.position;
    this.state.playing = false;
    this.stopAt = Infinity;
    this.music.stop();
  }

  toggle() {
    if (this.state.playing) this.pause();
    else this.play();
  }

  // jump shows a slide with its content in, for editing.
  jump(index: number) {
    const wasPlaying = this.state.playing;
    this.pause();
    index = Math.max(0, Math.min(index, this.renderer.slides.length - 1));
    this.state.time = this.renderer.stillOf(index);
    this.jumpedTo = index;
    this.state.index = index;
    this.draw();
    if (wasPlaying) this.play();
  }

  // jumpTo shows a slide of the project, or returns false when there is none. One that takes several slides shows the last
  // one, with the result.
  jumpTo(id: string): boolean {
    const index = this.renderer.slides.findLastIndex((s) => s.id === id);
    if (index >= 0) this.jump(index);
    return index >= 0;
  }

  // go plays a slide from its start while the music just goes on, for watching.
  go(index: number) {
    if (this.state.exporting || index < 0) return;
    if (index >= this.renderer.slides.length) {
      this.finish();
      return;
    }
    this.state.time = this.renderer.startOf(index);
    // Right away, for several swipes in a row.
    this.state.index = index;
    this.state.ended = false;
    this.jumpedTo = -1;
    if (this.state.playing) this.rebase();
    else this.play(false);
  }

  restart() {
    this.pause();
    this.jumpedTo = -1;
    this.state.time = 0;
    this.play();
  }

  // showTransition plays the change into a slide and stops once its content is in.
  showTransition(id: string) {
    const index = this.renderer.slides.findIndex((s) => s.id === id);
    if (index < 1) return;
    this.pause();
    this.jumpedTo = -1;
    this.state.time = this.renderer.startOf(index) - 0.6;
    this.play();
    this.stopAt = this.renderer.startOf(index) + Math.min(2.8, this.renderer.secondsOf(index) * 0.8);
  }

  // picture returns a slide with its content in, as a canvas of its own.
  async picture(index: number, width = this.canvas.width): Promise<HTMLCanvasElement> {
    await this.assets.loadAll(projectAssets(this.project!));
    await this.renderer.preload();
    this.renderer.drawFrame(this.renderer.stillOf(index));
    const copy = document.createElement("canvas");
    copy.width = width;
    copy.height = Math.round((width * this.canvas.height) / this.canvas.width);
    const ctx = copy.getContext("2d")!;
    ctx.imageSmoothingQuality = "high";
    ctx.drawImage(this.canvas, 0, 0, copy.width, copy.height);
    this.draw();
    return copy;
  }

  // save creates the video and downloads it.
  async save(format: string) {
    if (!this.renderer.slides.length || this.state.exporting) return;
    this.pause();
    this.abort = new AbortController();
    Object.assign(this.state, { exporting: true, progress: 0, status: "Getting ready…" });
    try {
      await this.assets.loadAll(projectAssets(this.project!));
      const result = await exportVideo(this.renderer, this.music, {
        format,
        signal: this.abort.signal,
        onStart: (realTime) => (this.state.status = exportStatus(realTime)),
        onProgress: (progress) => (this.state.progress = progress),
        onFinishing: () => (this.state.status = "Finishing the file…"),
      });
      if (result) {
        const name = `${videoName(this.project!.title)}.${result.ext}`;
        download(result.blob, name);
        this.state.status = `Done! Saved as ${name} (${(result.blob.size / 1024 / 1024).toFixed(1)} MB).`;
      } else {
        this.state.status = "Canceled.";
      }
    } catch (error) {
      console.error(error);
      this.state.status = `That didn't work: ${errorMessage(error)}`;
    } finally {
      this.abort = null;
      this.state.exporting = false;
      this.draw();
    }
  }

  cancel() {
    this.abort?.abort();
  }

  close() {
    this.closed = true;
    this.cancel();
    this.pause();
    this.music.close();
    this.assets.close();
    document.removeEventListener("visibilitychange", this.onHide);
  }
}
