// The order matters: worker.mjs starts the program.
import "./d1.mjs";
export { default, GoichiHub } from "./build/worker.mjs";
