// pi extension: prepends the cmdok shim dir to the bash tool's PATH.
// Install with: pi install git:github.com/mkusaka/cmdok
import { createBashTool, type ExtensionAPI } from "@earendil-works/pi-coding-agent";
import { execFileSync } from "node:child_process";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const resolver = join(dirname(fileURLToPath(import.meta.url)), "..", "scripts", "cmdok-bin.sh");
let cmdok: string | undefined;

export default function (pi: ExtensionAPI) {
	const bashTool = createBashTool(process.cwd(), {
		spawnHook: ({ command, cwd, env }) => {
			cmdok ??= execFileSync(resolver, { env, encoding: "utf8" }).trim();
			const args = ["env", "--json", "--agent", "pi", "--session", env.PI_SESSION_ID ?? ""];
			const vars = JSON.parse(execFileSync(cmdok, args, { env, encoding: "utf8" }));
			return { command, cwd, env: { ...env, ...vars } };
		},
	});

	pi.registerTool({
		...bashTool,
		execute: async (id, params, signal, onUpdate, ctx) => bashTool.execute(id, params, signal, onUpdate, ctx),
	});
}
