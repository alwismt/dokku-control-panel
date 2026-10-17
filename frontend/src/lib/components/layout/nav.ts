import {
	ActivityIcon,
	BoxesIcon,
	DatabaseIcon,
	LayoutDashboardIcon,
	PackageIcon,
	ServerIcon,
	SettingsIcon,
	UsersIcon,
	type IconComponent
} from '$lib/icons.ts';

export interface NavItem {
	label: string;
	href: string;
	icon: IconComponent;
	/** Extra path prefixes that should also mark this item active. */
	match?: string[];
}

export const NAV_ITEMS: NavItem[] = [
	{ label: 'Dashboard', href: '/', icon: LayoutDashboardIcon },
	{ label: 'Applications', href: '/apps', icon: BoxesIcon },
	{ label: 'Services', href: '/services', icon: DatabaseIcon },
	{ label: 'Docker', href: '/docker', icon: PackageIcon },
	{ label: 'Servers', href: '/servers', icon: ServerIcon },
	{ label: 'Activity', href: '/activity', icon: ActivityIcon },
	{ label: 'Users', href: '/users', icon: UsersIcon },
	{ label: 'Settings', href: '/settings', icon: SettingsIcon }
];

export function isActive(pathname: string, item: NavItem): boolean {
	if (item.href === '/') return pathname === '/';
	return [item.href, ...(item.match ?? [])].some(
		(prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`)
	);
}

/** Section labels used for breadcrumbs. */
export const SEGMENT_LABELS: Record<string, string> = {
	apps: 'Applications',
	services: 'Services',
	docker: 'Docker',
	servers: 'Servers',
	activity: 'Activity',
	users: 'Users',
	settings: 'Settings',
	logs: 'Logs',
	environment: 'Environment',
	domains: 'Domains',
	tls: 'TLS',
	processes: 'Processes'
};
