import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";

export default defineConfig({
  root: "internal/web",
  publicDir: "static",
  plugins: [svelte()],
  build: { outDir: "app" },
});
