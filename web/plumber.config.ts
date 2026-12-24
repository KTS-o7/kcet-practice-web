// Inferred by React Plumber. Review token sources and habits with the design owner.
// Components: 29 found in src/components.
export default {
  "css": "src/index.css",
  "decisions": {
    "type": {
      "inferred": true,
      "from": [
        "css:src/index.css#--font-*", // 3 tokens; its name begins --font-
        "css:src/index.css#--text-*" // 20 tokens; its name begins --text-
      ]
    },
    "color": {
      "inferred": true,
      "from": [
        "css:src/index.css#--color-*" // 24 tokens; its name begins --color-; its name begins --color-line-
      ]
    },
    "radius": {
      "inferred": true,
      "from": [
        "css:src/index.css#--radius-*" // 3 tokens; its name begins --radius-
      ]
    },
    "motion": {
      "inferred": true,
      "from": [
        "css:src/index.css#--ease-*" // 1 token; its name begins --ease-
      ]
    }
  },
  "components": {
    "from": "directory:src/components"
  },
  "habits": [
    "hover-gate", // 12 breaks
    "focus-outline", // 0 breaks
    "transition-named", // 0 breaks
    "no-ease-in", // 0 breaks
    // "logical-inline", // 58 breaks
    // "viewport-dynamic", // 4 breaks
    // "safe-area-fallback", // 0 breaks
    // "overflow-clip", // 6 breaks
    // "overscroll-contain", // 6 breaks
    // "tracking-em", // 0 breaks
    // "composited-motion", // 1 breaks
    // "reduced-motion-fade", // 2 breaks
    // "font-metrics", // 0 breaks
    // "real-quotes", // 0 breaks
    // "color-scheme", // 0 breaks
  ]
};
