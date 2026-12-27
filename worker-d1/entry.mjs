// The order matters: worker.mjs starts the program.
import "./d1.mjs";
export { default } from "./build/worker.mjs";
