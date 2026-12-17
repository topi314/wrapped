export default defineAppConfig({
  ui: {
    colors: {
      // Both are defined in assets/css/main.css.
      primary: "spark",
      neutral: "ink",
    },
    // Buttons are the bright green with dark text in both modes.
    button: {
      compoundVariants: [
        {
          color: "primary",
          variant: "solid",
          class: "bg-spark-300 text-ink-950 hover:bg-spark-400 active:bg-spark-400 disabled:bg-spark-300 aria-disabled:bg-spark-300 focus-visible:outline-primary",
        },
      ],
    },
  },
});
