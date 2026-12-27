// The D1 driver looks for the bindings here.
import { env } from "cloudflare:workers";
globalThis.context = { env };
