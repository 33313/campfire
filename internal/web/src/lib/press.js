const THRESHOLD = 5;

function swallowClick() {
  const eat = (e) => { e.preventDefault(); e.stopPropagation(); };
  addEventListener("click", eat, { capture: true, once: true });
  setTimeout(() => removeEventListener("click", eat, { capture: true }));
}

export function press(down, { lift, move, end }) {
  let live = false;

  function follow(e) {
    if (!live) {
      if (Math.hypot(e.clientX - down.clientX, e.clientY - down.clientY) < THRESHOLD) return;
      live = true;
      getSelection()?.removeAllRanges();
      document.body.classList.add("grabbing");
      lift();
    }
    move(e);
  }

  function finish(cancelled) {
    document.body.classList.remove("grabbing");
    removeEventListener("pointermove", follow);
    removeEventListener("pointerup", release);
    removeEventListener("pointercancel", abort);
    removeEventListener("keydown", escape);
    if (live) swallowClick();
    end(cancelled);
  }

  const release = () => finish(false);
  const abort = () => finish(true);
  function escape(e) {
    if (e.key !== "Escape") return;
    if (live) addEventListener("pointerup", swallowClick, { capture: true, once: true });
    finish(true);
  }

  addEventListener("pointermove", follow);
  addEventListener("pointerup", release);
  addEventListener("pointercancel", abort);
  addEventListener("keydown", escape);
}
