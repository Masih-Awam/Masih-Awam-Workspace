export interface LoginShowcaseSlide {
  id: string;
  image: string;
  eyebrow: string;
  title: string;
  description: string;
}

export const LOGIN_SHOWCASE_SLIDES: readonly LoginShowcaseSlide[] = [
  {
    id: "workspace",
    image: "/assets/auth-studio-horizon.jpg",
    eyebrow: "LOCAL-FIRST WORKSPACE",
    title: "Turn ideas into real software.",
    description:
      "Design screens, business rules, and shared databases in one workspace — everything lives locally on your machine and stays yours.",
  },
  {
    id: "interface",
    image: "/assets/auth-visual-interface.jpg",
    eyebrow: "VISUAL INTERFACE",
    title: "Compose screens without boilerplate.",
    description:
      "Arrange layouts, inspect responsive breakpoints live, and preview desktop or mobile canvases without leaving the studio.",
  },
  {
    id: "logic",
    image: "/assets/auth-visual-logic.jpg",
    eyebrow: "VISUAL LOGIC & FLOWS",
    title: "Map flows you can actually trace.",
    description:
      "Build client actions, server handlers, and automated tests visually — every branch and expression is checked before you publish.",
  },
  {
    id: "data",
    image: "/assets/auth-visual-data.jpg",
    eyebrow: "SHARED DATA & SCHEMAS",
    title: "One schema, ready across projects.",
    description:
      "Model tables, inspect ER diagrams, and run SQL queries directly — share data across frontend and backend with 1-Click Publish.",
  },
];

export const CAROUSEL_INTERVAL_MS = 6500;
