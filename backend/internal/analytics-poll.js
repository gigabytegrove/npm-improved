// Bound work between complete file chunks, never abandon a selected chunk.
// Each collector retains its own round-robin position across timer ticks.
export function createAnalyticsPoll(budgetMs, clock = () => performance.now()) {
  let nextName = null;
  return (names, processFile) => {
    if (!names.length) { nextName = null; return 0; }
    const found = nextName === null ? -1 : names.indexOf(nextName);
    const start = found < 0 ? 0 : found;
    const deadline = clock() + budgetMs;
    let accepted = 0;
    for (let offset = 0; offset < names.length; offset++) {
      const index = (start + offset) % names.length;
      // Even when a slow host exhausts its budget, attempt at least one file.
      if (offset > 0 && clock() >= deadline) break;
      accepted += processFile(names[index]);
      nextName = names[(index + 1) % names.length];
    }
    return accepted;
  };
}
