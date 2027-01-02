// The js-toolchain gate: checks the mechanical rules of the JavaScript Toolchain Convention over the tracked tree.
// The logic is in lib/check-js-toolchain.mjs.
import { checkJsToolchain } from "./lib/check-js-toolchain.mjs";

process.exitCode = checkJsToolchain({ stderr: process.stderr, stdout: process.stdout });
