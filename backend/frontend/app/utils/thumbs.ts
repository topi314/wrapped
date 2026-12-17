import { buildSlides, H, loadFont, loadLanguage, Renderer, W } from "~/engine";
import type { Project } from "~/engine";

// Thumbs draws small pictures of all slides, one after another, so typing stays fast.
export class Thumbs {
  private renderer: Renderer;
  private canvases = new Map<string, HTMLCanvasElement>();
  // drawn has what each picture shows, so only those that changed are drawn again.
  private drawn = new Map<string, string>();
  private project: Project | null = null;
  private timer = 0;
  private round = 0;

  constructor(resolveImage: (ref: string) => string | null) {
    const canvas = document.createElement("canvas");
    canvas.width = W;
    canvas.height = H;
    this.renderer = new Renderer(canvas, { resolveImage, onImageLoad: () => this.refresh() });
  }

  // attach is told where the picture of a slide goes, null when it is gone.
  attach(id: string, canvas: HTMLCanvasElement | null) {
    if (!canvas) {
      this.canvases.delete(id);
      this.drawn.delete(id);
    } else if (this.canvases.get(id) !== canvas) {
      this.canvases.set(id, canvas);
      this.drawn.delete(id);
      this.schedule();
    }
  }

  // refresh draws everything again, for example after a picture arrived.
  refresh() {
    this.drawn.clear();
    this.schedule();
  }

  show(project: Project) {
    this.project = project;
    this.schedule();
  }

  private schedule() {
    clearTimeout(this.timer);
    const round = ++this.round;
    this.timer = window.setTimeout(() => void this.run(round), 200);
  }

  private async run(round: number) {
    if (!this.project) return;
    const project = { ...this.project, slides: this.project.slides.map((s) => ({ ...s, hidden: false })) };
    await Promise.all([loadLanguage(project.language), loadFont(project.theme.font)]);
    if (round !== this.round) return;
    const slides = buildSlides(project);
    this.renderer.setSlides(slides, project.theme, project.transitionSpeed, project.seed);
    this.renderer.refresh();
    const look = JSON.stringify(project.theme) + project.language;
    for (const { id } of project.slides) {
      const target = this.canvases.get(id);
      const index = slides.findLastIndex((s) => s.id === id);
      const shown = look + index + JSON.stringify(slides[index]);
      if (!target || index < 0 || this.drawn.get(id) === shown) continue;
      await new Promise((resolve) => setTimeout(resolve));
      if (round !== this.round) return;
      this.renderer.drawFrame(this.renderer.stillOf(index));
      const ctx = target.getContext("2d")!;
      ctx.imageSmoothingQuality = "high";
      ctx.drawImage(this.renderer.canvas, 0, 0, target.width, target.height);
      this.drawn.set(id, shown);
    }
  }

  close() {
    clearTimeout(this.timer);
    this.round++;
  }
}
