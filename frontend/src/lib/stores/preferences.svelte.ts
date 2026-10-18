import { browser } from '$app/env';

/**
 * Client-side UI preferences, persisted in localStorage. (Theme itself is owned by mode-watcher.)
 * Nothing sensitive is ever stored here.
 */
const KEY = 'dokku-panel:preferences:v1';

interface Stored {
	sidebarCollapsed: boolean;
	appsView: 'cards' | 'table';
	logLines: number;
	logAutoscroll: boolean;
	dashboardAutoRefresh: boolean;
	compactTables: boolean;
}

const DEFAULTS: Stored = {
	sidebarCollapsed: false,
	appsView: 'cards',
	logLines: 200,
	logAutoscroll: true,
	dashboardAutoRefresh: false,
	compactTables: false
};

class Preferences {
	sidebarCollapsed = $state(DEFAULTS.sidebarCollapsed);
	appsView = $state<Stored['appsView']>(DEFAULTS.appsView);
	logLines = $state(DEFAULTS.logLines);
	logAutoscroll = $state(DEFAULTS.logAutoscroll);
	dashboardAutoRefresh = $state(DEFAULTS.dashboardAutoRefresh);
	compactTables = $state(DEFAULTS.compactTables);

	#loaded = false;

	/** Call once on the client (in `onMount`) to hydrate from localStorage. */
	load() {
		if (!browser || this.#loaded) return;
		this.#loaded = true;
		try {
			const raw = localStorage.getItem(KEY);
			if (!raw) return;
			const parsed = JSON.parse(raw) as Partial<Stored>;
			if (typeof parsed.sidebarCollapsed === 'boolean')
				this.sidebarCollapsed = parsed.sidebarCollapsed;
			if (parsed.appsView === 'cards' || parsed.appsView === 'table')
				this.appsView = parsed.appsView;
			if (typeof parsed.logLines === 'number' && parsed.logLines >= 10 && parsed.logLines <= 1000)
				this.logLines = Math.round(parsed.logLines);
			if (typeof parsed.logAutoscroll === 'boolean') this.logAutoscroll = parsed.logAutoscroll;
			if (typeof parsed.dashboardAutoRefresh === 'boolean')
				this.dashboardAutoRefresh = parsed.dashboardAutoRefresh;
			if (typeof parsed.compactTables === 'boolean') this.compactTables = parsed.compactTables;
		} catch {
			// corrupted storage: fall back to defaults
		}
	}

	save() {
		if (!browser || !this.#loaded) return;
		const value: Stored = {
			sidebarCollapsed: this.sidebarCollapsed,
			appsView: this.appsView,
			logLines: this.logLines,
			logAutoscroll: this.logAutoscroll,
			dashboardAutoRefresh: this.dashboardAutoRefresh,
			compactTables: this.compactTables
		};
		try {
			localStorage.setItem(KEY, JSON.stringify(value));
		} catch {
			// storage full / disabled
		}
	}

	reset() {
		Object.assign(this, DEFAULTS);
		this.save();
	}
}

export const preferences = new Preferences();
