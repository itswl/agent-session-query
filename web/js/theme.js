// Runs before the first paint, so that a chosen theme never flashes the other one — and so
// that the system's own bar is painted in it too, where one is painted from the page as the
// page loads (an iPhone's Home Screen app): a colour given to such a bar later is not taken.
try {
  const theme = localStorage.getItem('asq-theme');
  if (theme === 'light' || theme === 'dark') {
    document.documentElement.dataset.theme = theme;
    // Each theme-color meta carries its colour and is the one shown while its media query
    // holds: a chosen theme is said by giving every one of them that theme's colour
    const metas = Array.from(document.querySelectorAll('meta[name="theme-color"]'));
    const chosen = metas.find((m) => m.media.includes(theme));
    if (chosen) for (const m of metas) m.content = chosen.content;
  }
} catch { /* storage refused: the system's choice stands */ }
