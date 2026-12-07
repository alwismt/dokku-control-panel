/**
 * Map legacy SvelteKit action URLs (`/apps?/restart`) to Go REST endpoints.
 */
export function resolveAction(
	url: string,
	fields: Record<string, string | undefined>,
	currentPath = '/'
): { path: string; method: 'POST' | 'PUT' | 'DELETE'; body: Record<string, unknown> } {
	const body: Record<string, unknown> = {};
	if (fields.confirmName !== undefined) body.confirm = fields.confirmName;
	for (const [k, v] of Object.entries(fields)) if (v !== undefined) body[k] = v;

	const resolved = new URL(url || currentPath, `http://panel.invalid${currentPath}`);
	const [pathPart, actionPart] = (resolved.pathname + resolved.search).split('?/');
	const action = actionPart ?? '';
	const path = pathPart.replace(/\?.*$/, '');

	if (path.startsWith('/api/')) {
		return { path, method: 'POST', body };
	}

	if (path === '/apps' || path === '/apps/') {
		const name = String(fields.name ?? '');
		switch (action) {
			case 'startCreate':
				return { path: '/api/apps', method: 'POST', body: { name } };
			case 'destroy':
			case 'startDestroy':
				return {
					path: `/api/apps/${encodeURIComponent(name)}`,
					method: 'DELETE',
					body: { confirm: fields.confirm ?? fields.confirmName }
				};
			case 'restart':
			case 'rebuild':
			case 'start':
			case 'stop':
				return {
					path: `/api/apps/${encodeURIComponent(name)}/${action}`,
					method: 'POST',
					body: {}
				};
		}
	}

	if (path === '/services' || path === '/services/') {
		if (action === 'startProvision') {
			return {
				path: '/api/services',
				method: 'POST',
				body: { plugin: fields.plugin, name: fields.name }
			};
		}
	}

	if (path === '/servers' || path === '/servers/') {
		if (action === 'select') {
			return { path: '/api/servers/select', method: 'POST', body: { serverId: fields.serverId } };
		}
		if (action === 'delete') {
			return {
				path: `/api/servers/${encodeURIComponent(String(fields.serverId ?? ''))}`,
				method: 'DELETE',
				body: {}
			};
		}
		if (action === 'create') {
			if (fields.port !== undefined) body.port = Number(fields.port);
			return { path: '/api/servers', method: 'POST', body };
		}
	}

	if (action) {
		const base = path.startsWith('/') ? path : `/${path}`;
		const appMatch = base.match(/^\/apps\/([^/]+)/);
		if (appMatch) {
			const name = decodeURIComponent(appMatch[1]);
			const map: Record<string, string> = {
				refreshInfrastructure: `/api/apps/${encodeURIComponent(name)}/infrastructure/refresh`,
				add: `/api/apps/${encodeURIComponent(name)}/domains/add`,
				remove: `/api/apps/${encodeURIComponent(name)}/domains/remove`,
				set: `/api/apps/${encodeURIComponent(name)}/env/set`,
				bulk: `/api/apps/${encodeURIComponent(name)}/env/bulk`,
				unset: `/api/apps/${encodeURIComponent(name)}/env/unset`,
				reveal: `/api/apps/${encodeURIComponent(name)}/env/reveal`,
				scale: `/api/apps/${encodeURIComponent(name)}/processes/scale`,
				restart: `/api/apps/${encodeURIComponent(name)}/processes/restart`,
				enable: `/api/apps/${encodeURIComponent(name)}/tls/enable`,
				disable: `/api/apps/${encodeURIComponent(name)}/tls/disable`,
				saveMetadata: `/api/apps/${encodeURIComponent(name)}/metadata`
			};
			if (map[action]) {
				if (action === 'add' && fields.domains !== undefined) {
					body.domains = fields.domains.split(/[\s,]+/).filter(Boolean);
				}
				const method = action === 'saveMetadata' ? 'PUT' : 'POST';
				return { path: map[action], method, body };
			}
		}
		const svcMatch = base.match(/^\/services\/([^/]+)\/([^/]+)/);
		if (svcMatch) {
			const plugin = decodeURIComponent(svcMatch[1]);
			const name = decodeURIComponent(svcMatch[2]);
			const prefix = `/api/services/${encodeURIComponent(plugin)}/${encodeURIComponent(name)}`;
			const map: Record<string, { path: string; method: 'POST' | 'DELETE' }> = {
				link: { path: `${prefix}/link`, method: 'POST' },
				unlink: { path: `${prefix}/unlink`, method: 'POST' },
				startDestroy: { path: prefix, method: 'DELETE' },
				start: { path: `${prefix}/start`, method: 'POST' },
				stop: { path: `${prefix}/stop`, method: 'POST' },
				restart: { path: `${prefix}/restart`, method: 'POST' }
			};
			if (map[action]) return { path: map[action].path, method: map[action].method, body };
		}
		if (base === '/docker' && action === 'refresh') {
			return { path: '/api/docker/refresh', method: 'POST', body: {} };
		}
		if (base === '/users' && action === 'changePassword') {
			return { path: '/api/auth/change-password', method: 'POST', body };
		}
	}

	return { path: path.startsWith('/api/') ? path : `/api${path}`, method: 'POST', body };
}
