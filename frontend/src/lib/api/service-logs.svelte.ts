export interface ServiceLogLine {
	id: number;
	stream: 'stdout' | 'stderr';
	text: string;
}

export class ServiceLogStream {
	static readonly maxLines = 5000;
	lines = $state.raw<ServiceLogLine[]>([]);
	connection = $state<'idle' | 'connecting' | 'live' | 'ended' | 'error'>('idle');
	error = $state<string | null>(null);
	endReason = $state('');
	paused = $state(false);
	pendingCount = $state(0);
	private source: EventSource | null = null;
	private incoming: ServiceLogLine[] = [];
	private held: ServiceLogLine[] = [];
	private frame = 0;
	private nextId = 0;

	connect(url: string) {
		this.disconnect();
		this.clear();
		this.paused = false;
		this.error = null;
		this.endReason = '';
		this.connection = 'connecting';
		const source = new EventSource(url);
		this.source = source;
		const current = () => this.source === source;
		source.addEventListener('ready', () => {
			if (current()) this.connection = 'live';
		});
		source.addEventListener('log', (event) => {
			if (!current()) return;
			try {
				const payload = JSON.parse((event as MessageEvent<string>).data);
				if (typeof payload.text !== 'string') return;
				this.incoming.push({
					id: this.nextId++,
					stream: payload.stream === 'stderr' ? 'stderr' : 'stdout',
					text: payload.text
				});
				if (this.incoming.length > ServiceLogStream.maxLines)
					this.incoming.splice(0, this.incoming.length - ServiceLogStream.maxLines);
				if (!this.frame) this.frame = requestAnimationFrame(() => this.flush());
			} catch {
				/* Ignore malformed frames. */
			}
		});
		source.addEventListener('end', (event) => {
			if (!current()) return;
			try {
				this.endReason = JSON.parse((event as MessageEvent<string>).data).reason ?? 'exit';
			} catch {
				this.endReason = 'exit';
			}
			this.disconnect();
			this.connection = 'ended';
		});
		source.addEventListener('error', (event) => {
			if (!current()) return;
			let message = 'Connection to the service log stream was lost.';
			try {
				const payload = JSON.parse((event as MessageEvent<string>).data);
				if (typeof payload.message === 'string') message = payload.message;
			} catch {
				/* Transport errors do not carry JSON. */
			}
			this.disconnect();
			this.error = message;
			this.connection = 'error';
		});
	}

	private append(batch: ServiceLogLine[]) {
		this.lines = [...this.lines, ...batch].slice(-ServiceLogStream.maxLines);
	}

	private flush() {
		if (this.frame) cancelAnimationFrame(this.frame);
		this.frame = 0;
		if (!this.incoming.length) return;
		const batch = this.incoming;
		this.incoming = [];
		if (this.paused) {
			this.held = [...this.held, ...batch].slice(-ServiceLogStream.maxLines);
			this.pendingCount = this.held.length;
		} else this.append(batch);
	}

	togglePause() {
		this.flush();
		this.paused = !this.paused;
		if (!this.paused) {
			this.append(this.held);
			this.held = [];
			this.pendingCount = 0;
		}
	}

	clear() {
		if (this.frame) cancelAnimationFrame(this.frame);
		this.frame = 0;
		this.lines = [];
		this.incoming = [];
		this.held = [];
		this.pendingCount = 0;
	}

	disconnect() {
		this.source?.close();
		this.source = null;
		this.flush();
		// Terminal output must remain visible even when the viewer was paused.
		if (this.held.length) {
			this.append(this.held);
			this.held = [];
		}
		this.pendingCount = 0;
		this.paused = false;
		this.connection = 'idle';
	}
}
