import { mount } from "svelte";
import "./fonts.css";
import "./base.css";
import "./board.css";
import "./style.css";
import App from "./App.svelte";

for (const type of ["keydown", "pointerdown"]) {
  addEventListener(type, (e) => {
    for (const a of e.target.getAnimations?.() || []) {
      if (a.animationName === "caret") a.currentTime = 0;
    }
  }, true);
}

export default mount(App, { target: document.getElementById("app") });
