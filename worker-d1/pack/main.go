// Command pack puts a Worker together in build/: the program, the JavaScript
// that starts it, and the wasm_exec.js of the Go version that compiled it.
// wrangler runs it, see wrangler.toml.
package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	// nojsonv2 leaves out a second JSON package of Go 1.27, 240 KB of the 3 MB the
	// free plan allows. A later Go may drop the switch; the build works without it.
	build := exec.Command("go", "build", "-trimpath", "-ldflags", "-s -w", "-o", "build/app.wasm", ".")
	build.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm", "GOEXPERIMENT=nojsonv2")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		log.Fatal(err)
	}
	goichi := output("go", "list", "-m", "-f", "{{.Dir}}", "github.com/goichi-dev/goichi")
	copyFile(filepath.Join(goichi, "workers", "worker.mjs"))
	copyFile(filepath.Join(output("go", "env", "GOROOT"), "lib", "wasm", "wasm_exec.js"))
}

func output(name string, args ...string) string {
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		log.Fatalf("%s: %v", name, err)
	}
	return strings.TrimSpace(string(out))
}

func copyFile(from string) {
	b, err := os.ReadFile(from)
	if err == nil {
		err = os.WriteFile(filepath.Join("build", filepath.Base(from)), b, 0o644)
	}
	if err != nil {
		log.Fatal(err)
	}
}
