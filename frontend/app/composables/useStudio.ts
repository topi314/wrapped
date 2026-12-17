import type { InjectionKey, Ref } from "vue";
import type { Project, Slide } from "~/engine";
import { addPhoto } from "~/engine";

// Studio is what the parts of the editor share.
export interface Studio {
  project: Ref<Project>;
  player: Player;
  thumbs: Thumbs;
  // selected is the slide whose content is being edited.
  selected: Ref<Slide | undefined>;
  // block is the selected block of a free canvas.
  block: Ref<string>;
  select: (id: string) => void;
  // pickPhoto stores a picture and returns its id, or null when that didn't work.
  pickPhoto: (file: Blob) => Promise<string | null>;
}

const key: InjectionKey<Studio> = Symbol("studio");

export const provideStudio = (studio: Studio) => provide(key, studio);

export function useStudio(): Studio {
  const studio = inject(key);
  if (!studio) throw new Error("This only works inside of the editor");
  return studio;
}

// usePhotoPicker stores pictures and tells the user when one doesn't work.
export function usePhotoPicker() {
  const toast = useToast();
  return async (file: Blob) => {
    try {
      return await addPhoto(file);
    } catch (error) {
      toast.add({ title: "That picture doesn't work", description: errorMessage(error), color: "error" });
      return null;
    }
  };
}
