import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ServiceLogStream } from './service-logs.svelte.ts';

class FakeEventSource extends EventTarget {
	static instances: FakeEventSource[] = [];
	closed = false;
	constructor(readonly url: string) {
		super();
		FakeEventSource.instances.push(this);
	}
	close() {
		this.closed = true;
	}
	emit(type: string, payload?: unknown) {
		this.dispatchEvent(new MessageEvent(type, { data: JSON.stringify(payload) }));
	}
}
let frame: FrameRequestCallback | undefined;
function flushFrame() {
	const callback = frame;
	frame = undefined;
	callback?.(0);
}
function latest() {
	return FakeEventSource.instances.at(-1)!;
}
beforeEach(() => {
	FakeEventSource.instances = [];
	frame = undefined;
	vi.stubGlobal('EventSource', FakeEventSource);
	vi.stubGlobal('requestAnimationFrame', (callback: FrameRequestCallback) => {
		frame = callback;
		return 1;
	});
	vi.stubGlobal('cancelAnimationFrame', () => {
		frame = undefined;
	});
});
afterEach(() => vi.unstubAllGlobals());

describe('service log streaming', () => {
	it('buffers while paused and retains final output on timeout', () => {
		const logs = new ServiceLogStream();
		logs.connect('/stream?lines=200');
		expect(logs.connection).toBe('connecting');
		latest().emit('ready');
		latest().emit('log', { text: 'initial', stream: 'stdout' });
		flushFrame();
		logs.togglePause();
		latest().emit('log', { text: 'diagnostic', stream: 'stderr' });
		flushFrame();
		expect(logs.lines.map((l) => l.text)).toEqual(['initial']);
		expect(logs.pendingCount).toBe(1);
		logs.togglePause();
		expect(logs.lines.at(-1)?.stream).toBe('stderr');
		latest().emit('log', { text: 'final' });
		latest().emit('end', { reason: 'timeout' });
		expect(logs.lines.map((l) => l.text)).toEqual(['initial', 'diagnostic', 'final']);
		expect(logs.connection).toBe('ended');
		expect(logs.endReason).toBe('timeout');
		expect(latest().closed).toBe(true);
	});
	it('bounds incoming, displayed and paused output and clears queued frames', () => {
		const logs = new ServiceLogStream();
		logs.connect('/stream');
		for (let i = 0; i < 5100; i++) latest().emit('log', { text: `line ${i}` });
		flushFrame();
		expect(logs.lines.length).toBe(5000);
		expect(logs.lines[0].text).toBe('line 100');
		logs.togglePause();
		for (let i = 0; i < 5100; i++) {
			latest().emit('log', { text: `held ${i}` });
			if (i % 100 === 0) flushFrame();
		}
		flushFrame();
		expect(logs.pendingCount).toBe(5000);
		logs.togglePause();
		expect(logs.lines.length).toBe(5000);
		expect(logs.lines[0].text).toBe('held 100');
		latest().emit('log', { text: 'queued' });
		logs.clear();
		flushFrame();
		expect(logs.lines).toEqual([]);
		expect(logs.pendingCount).toBe(0);
	});
	it('closes old sources and rejects stale callbacks and replayed backlog', () => {
		const logs = new ServiceLogStream();
		logs.connect('/old');
		const old = latest();
		old.emit('log', { text: 'old backlog' });
		logs.connect('/new?lines=500');
		expect(old.closed).toBe(true);
		old.emit('log', { text: 'stale' });
		old.emit('error', { message: 'stale error' });
		latest().emit('ready');
		latest().emit('log', { text: 'new backlog' });
		flushFrame();
		expect(logs.lines.map((l) => l.text)).toEqual(['new backlog']);
		expect(logs.error).toBeNull();
		expect(logs.connection).toBe('live');
		logs.disconnect();
		latest().emit('log', { text: 'after cleanup' });
		flushFrame();
		expect(logs.lines.map((l) => l.text)).toEqual(['new backlog']);
	});
	it('retains output and closes on command and transport errors without auto reconnect', () => {
		const logs = new ServiceLogStream();
		logs.connect('/stream');
		latest().emit('log', { text: 'last output' });
		latest().emit('error', { message: 'command failed' });
		latest().emit('end', { reason: 'exit' });
		expect(logs.connection).toBe('error');
		expect(logs.error).toBe('command failed');
		expect(logs.lines[0].text).toBe('last output');
		expect(latest().closed).toBe(true);
		expect(FakeEventSource.instances.length).toBe(1);
		logs.connect('/stream');
		latest().dispatchEvent(new Event('error'));
		expect(logs.error).toContain('lost');
		expect(latest().closed).toBe(true);
	});
});
