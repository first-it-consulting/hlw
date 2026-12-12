/**
 * hlw: dynamic mlx-serve provider for opencode.
 *
 * opencode resolves "--model provider/id" against its configured providers,
 * so a harness entry like hlw's opencode-mlxs ("--model mlx-serve/{{model}}")
 * only works when a matching provider exists. This plugin fetches the model
 * list from the mlx-serve endpoint at startup and registers every
 * chat-capable model, so models loaded on the server appear in opencode
 * without manual edits.
 *
 * Installed by the hlw installer to ~/.config/opencode/plugin/ when
 * opencode is on PATH.
 *
 * Endpoint resolution order:
 *   1. $HLW_MLX_SERVE_ENDPOINT
 *   2. the "opencode-mlxs" harness endpoint in ~/.config/hlw/config.json
 *   3. http://127.0.0.1:11234
 *
 * The API key is read from $MLX_SERVE_KEY at load time and never stored here.
 */

import { readFileSync } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";
import type { Plugin } from "@opencode-ai/plugin";

const PROVIDER_ID = "mlx-serve";
const FALLBACK_ENDPOINT = "http://127.0.0.1:11234";
const FETCH_TIMEOUT_MS = 3000;

interface EndpointModel {
	id: string;
	capabilities?: string[];
	input_modalities?: string[];
	context_length?: number;
	agent_budget?: { output?: number };
}

function trimTrailingSlash(url: string): string {
	return url.replace(/\/+$/, "");
}

/** Resolve the mlx-serve base URL; see the header comment for the order. */
function resolveEndpoint(): string {
	const fromEnv = process.env.HLW_MLX_SERVE_ENDPOINT;
	if (fromEnv) {
		return trimTrailingSlash(fromEnv);
	}
	try {
		const configPath = join(homedir(), ".config", "hlw", "config.json");
		const config = JSON.parse(readFileSync(configPath, "utf8")) as {
			harnesses?: Record<string, { endpoint?: string }>;
		};
		const endpoint = config.harnesses?.["opencode-mlxs"]?.endpoint;
		if (endpoint) {
			return trimTrailingSlash(endpoint);
		}
	} catch {
		// No hlw config or unreadable: fall through to the default.
	}
	return FALLBACK_ENDPOINT;
}

export const HlwMlxServe: Plugin = async () => ({
	config: async (cfg) => {
		const endpoint = resolveEndpoint();
		let models: Record<string, unknown>;
		try {
			const response = await fetch(`${endpoint}/v1/models`, {
				signal: AbortSignal.timeout(FETCH_TIMEOUT_MS),
			});
			if (!response.ok) {
				throw new Error(`HTTP ${response.status}`);
			}
			const payload = (await response.json()) as { data?: EndpointModel[] };
			models = {};
			for (const model of payload.data ?? []) {
				if (!model?.id || !(model.capabilities ?? []).includes("chat")) {
					continue;
				}
				const input = (model.input_modalities ?? []).includes("image")
					? ["text", "image"]
					: ["text"];
				models[model.id] = {
					name: model.id,
					modalities: { input, output: ["text"] },
					limit: {
						context: model.context_length || 128000,
						output: model.agent_budget?.output || 16384,
					},
				};
			}
		} catch (error) {
			// Server down or unreachable: register nothing. opencode then
			// reports the provider as unknown, which is accurate.
			console.warn(
				`[hlw] mlx-serve provider not registered: ${endpoint}: ${(error as Error).message}`,
			);
			return;
		}

		if (Object.keys(models).length === 0) {
			console.warn(
				`[hlw] mlx-serve provider not registered: ${endpoint} serves no chat models`,
			);
			return;
		}

		cfg.provider = cfg.provider ?? {};
		cfg.provider[PROVIDER_ID] = {
			npm: "@ai-sdk/openai-compatible",
			name: "mlx-serve",
			options: {
				baseURL: `${endpoint}/v1`,
				// The key never lives in this file; the endpoint may ignore
				// it, but a real key from the environment is used when set.
				apiKey: process.env.MLX_SERVE_KEY || "mlx-serve",
			},
			models,
		} as (typeof cfg.provider)[string];
	},
});