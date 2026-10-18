// Apply the saved preference before first paint. Only UI preferences live in storage.
try {
	const mode = localStorage.getItem('mode-watcher-mode');
	if (mode === 'light' || (mode === 'system' && !matchMedia('(prefers-color-scheme: dark)').matches)) {
		document.documentElement.classList.remove('dark');
	}
} catch {
	// Storage can be unavailable; keep the default dark theme.
}
