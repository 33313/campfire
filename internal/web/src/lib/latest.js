export function latest() {
  let controller = null;
  let made = 0;
  return async (fetch) => {
    controller?.abort();
    const mine = (controller = new AbortController());
    const n = ++made;
    try {
      const value = await fetch(mine.signal);
      return n === made ? { value } : { superseded: true };
    } catch (error) {
      return n === made && error.name !== "AbortError" ? { error } : { superseded: true };
    }
  };
}
