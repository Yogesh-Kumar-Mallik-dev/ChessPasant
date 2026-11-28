// @vitest-environment happy-dom
import { describe, it, expect, beforeEach, vi } from 'vitest';
import { get } from 'svelte/store';
import { cn } from './utils';
import { PIECE_SVGS } from './chess/pieces';
import {
	PRODUCTION_DOMAIN,
	isTauriEnvironment,
	isNativeOrAppEnvironment,
	getApiBase,
	getWsBase,
	resolveMediaUrl
} from './config';
import { gameStore, resetGameStore } from './stores/game';
import { themeStore, appThemeStore, volumeStore, soundStore } from './stores/preferences';
import { authStore } from './stores/auth';

describe('Web Lib Modules Coverage', () => {
	beforeEach(() => {
		localStorage.clear();
		vi.restoreAllMocks();
	});

	it('cn merges tailwind and conditional classes', () => {
		expect(cn('px-2 py-1', 'px-4', false && 'hidden', 'text-white')).toBe('py-1 px-4 text-white');
	});

	it('PIECE_SVGS defines all 12 standard piece SVGs', () => {
		for (const key of ['P', 'N', 'B', 'R', 'Q', 'K', 'p', 'n', 'b', 'r', 'q', 'k']) {
			expect(PIECE_SVGS[key]).toContain('<svg');
		}
	});

	it('config helpers handle Web, Vite dev, and Tauri environments', () => {
		// Default happy-dom window
		expect(PRODUCTION_DOMAIN).toBe('chess.yogeshmallik.in');
		expect(isTauriEnvironment()).toBe(false);
		expect(isNativeOrAppEnvironment()).toBe(false);
		expect(getApiBase()).toBe('/api/v1');
		expect(getWsBase()).toMatch(/^ws:\/\/.+\/ws$/);
		expect(resolveMediaUrl('')).toBe('');
		expect(resolveMediaUrl('https://cdn.example.com/a.png')).toBe('https://cdn.example.com/a.png');
		expect(resolveMediaUrl('/avatars/a.png')).toBe('/avatars/a.png');

		// Tauri environment via __TAURI_INTERNALS__
		(window as any).__TAURI_INTERNALS__ = {};
		expect(isTauriEnvironment()).toBe(true);
		expect(isNativeOrAppEnvironment()).toBe(true);
		expect(getApiBase()).toBe(`https://${PRODUCTION_DOMAIN}/api/v1`);
		expect(getWsBase()).toBe(`wss://${PRODUCTION_DOMAIN}/ws`);
		expect(resolveMediaUrl('/avatars/a.png')).toBe(`https://${PRODUCTION_DOMAIN}/avatars/a.png`);
		expect(resolveMediaUrl('avatars/a.png')).toBe(`https://${PRODUCTION_DOMAIN}/avatars/a.png`);

		localStorage.setItem('chesspasant_api_base', 'http://127.0.0.1:8080/api/v1/');
		localStorage.setItem('chesspasant_ws_base', 'ws://127.0.0.1:8080/ws/');
		expect(getApiBase()).toBe('http://127.0.0.1:8080/api/v1');
		expect(getWsBase()).toBe('ws://127.0.0.1:8080/ws');
		delete (window as any).__TAURI_INTERNALS__;
	});

	it('gameStore and resetGameStore manage state cleanly', () => {
		gameStore.update((s) => ({ ...s, gameId: 'g1', status: 'playing', turn: 'black' }));
		expect(get(gameStore).gameId).toBe('g1');
		resetGameStore();
		expect(get(gameStore).gameId).toBeNull();
		expect(get(gameStore).status).toBe('waiting');
		expect(get(gameStore).turn).toBe('white');
	});

	it('preferences stores persist themes, volume, and sound toggle', () => {
		themeStore.set('emerald');
		expect(get(themeStore)).toBe('emerald');
		expect(localStorage.getItem('chess_board_theme')).toBe('emerald');

		appThemeStore.set('oled');
		expect(get(appThemeStore)).toBe('oled');
		expect(localStorage.getItem('chess_app_theme')).toBe('oled');
		expect(document.documentElement.getAttribute('data-app-theme')).toBe('oled');

		volumeStore.set(1.5);
		expect(get(volumeStore)).toBe(1);
		volumeStore.set(-0.2);
		expect(get(volumeStore)).toBe(0);

		soundStore.set(false);
		expect(get(soundStore)).toBe(false);
		soundStore.toggle();
		expect(get(soundStore)).toBe(true);
	});

	it('authStore handles init (no tokens), loginSuccess, updateUser, and updateRating', async () => {
		await authStore.init();
		expect(get(authStore).loading).toBe(false);
		expect(get(authStore).user).toBeNull();

		authStore.loginSuccess(
			{ id: 'u1', username: 'alice', email: 'alice@example.com' },
			{ accessToken: 'tok1', refreshToken: 'ref1' },
			{ blitz: 1200 }
		);
		expect(get(authStore).user?.username).toBe('alice');
		expect(localStorage.getItem('access_token')).toBe('tok1');

		authStore.updateUser({ bio: 'Grandmaster in training' });
		expect(get(authStore).user?.bio).toBe('Grandmaster in training');

		authStore.updateRating('puzzles', 1450);
		expect(get(authStore).ratings['puzzle']).toBe(1450);
		expect(get(authStore).ratings['puzzles']).toBe(1450);

		authStore.updateRating('puzzle', 1500);
		expect(get(authStore).ratings['puzzles']).toBe(1500);
	});
});
