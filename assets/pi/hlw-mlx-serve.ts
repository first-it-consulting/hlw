/**
 * hlw: dynamic mlx-serve provider for pi.
 *
 * pi resolves "--model provider/id" against its own registry, so a harness
 * entry like hlw's pi-mlxs ("--model mlx-serve/{{model}}") only works when a
 * matching provider is registered. This extension fetches the model list from
 * the mlx-serve endpoint at startup and registers every chat-capable model,
 * so models loaded on the server appear in pi without manual edits.
 *
 * Installed by the hlw installer to ~/.pi/agent/extensions/ when pi is on PATH.
 *
 * Endpoint resolution order:
 *   1. $HLW_MLX_SERVE_ENDPOINT
 *   2. the "pi-mlxs" harness endpoint in ~/.config/hlw/config.json
 *   3. http://127.0.0.1:11234
 *
 * The API key is never stored here: pi reads $MLX_SERVE_KEY at request time.
 */

import { readFileSync } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";
import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";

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
		const endpoint = config.harnesses?.["pi-mlxs"]?.endpoint;
		if (endpoint) {
			return trimTrailingSlash(endpoint);
		}
	} catch {
		// No hlw config or unreadable: fall through to the default.
	}
	return FALLBACK_ENDPOINT;
}

/** Map an endpoint model to pi's model config, or undefined if not chat. */
function toPiModel(model: EndpointModel) {
	if (!model?.id || !(model.capabilities ?? []).includes("chat")) {
		return undefined;
	}
	const input: ("text" | "image")[] = (model.input_modalities ?? []).includes("image")
		? ["text", "image"]
		: ["text"];
	return {
		id: model.id,
		name: model.id,
		reasoning: (model.capabilities ?? []).includes("reasoning"),
		input,
		cost: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
		contextWindow: model.context_length || 128000,
		maxTokens: model.agent_budget?.output || 16384,
	};
}

export default async function (pi: ExtensionAPI) {
	const endpoint = resolveEndpoint();
	let models: ReturnType<typeof toPiModel>[];
	try {
		const response = await fetch(`${endpoint}/v1/models`, {
			signal: AbortSignal.timeout(FETCH_TIMEOUT_MS),
		});
		if (!response.ok) {
			throw new Error(`HTTP ${response.status}`);
		}
		const payload = (await response.json()) as { data?: EndpointModel[] };
		models = (payload.data ?? [])
			.map(toPiModel)
			.filter((model): model is NonNullable<typeof model> => model !== undefined);
	} catch (error) {
		// Server down or unreachable: register nothing. pi then reports the
		// provider as unknown, which is accurate — nothing can be served.
		console.warn(`[hlw] mlx-serve provider not registered: ${endpoint}: ${(error as Error).message}`);
		return;
	}

	if (models.length === 0) {
		console.warn(`[hlw] mlx-serve provider not registered: ${endpoint} serves no chat models`);
		return;
	}

	pi.registerProvider(PROVIDER_ID, {
		name: "mlx-serve",
		baseUrl: `${endpoint}/v1`,
		api: "openai-completions",
		apiKey: "$MLX_SERVE_KEY",
		authHeader: true,
		models,
	});
}