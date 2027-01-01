;(() => {
  try {
    const value = localStorage.getItem('mh-theme') || 'auto'
    document.documentElement.dataset.theme =
      value === 'auto' ? (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light') : value
  } catch {}
})()
