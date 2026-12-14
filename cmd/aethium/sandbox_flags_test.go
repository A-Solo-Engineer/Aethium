package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runScript writes src into a temp dir and runs it through the CLI with args.
func runScript(t *testing.T, bin, src string, args ...string) (string, error) {
	t.Helper()
	dir := t.TempDir()
	script := filepath.Join(dir, "prog.aeth")
	if err := os.WriteFile(script, []byte(src), 0o644); err != nil {
		t.Fatalf("write script: %v", err)
	}
	full := append([]string{"run"}, args...)
	full = append(full, script)
	cmd := exec.Command(bin, full...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// TestCLISandboxDefaultsBlockDangerousOperations is the end-to-end P2 contract:
// a script that touches the filesystem, the network or a subprocess must fail
// when run with no opt-in flags.
func TestCLISandboxDefaultsBlockDangerousOperations(t *testing.T) {
	bin := buildBinary(t)

	cases := []struct {
		name string
		src  string
	}{
		{
			name: "subprocess",
			src:  "import os\nos.system('echo pwned')\n",
		},
		{
			name: "network",
			src:  "import http\nhttp.get('http://example.com')\n",
		},
		{
			name: "filesystem write",
			src:  "f = open('/tmp/aethium-sandbox-escape.txt', 'w')\nf.write('x')\nf.close()\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := runScript(t, bin, tc.src)
			if err == nil {
				t.Fatalf("%s was permitted by default; output: %s", tc.name, out)
			}
			if !strings.Contains(out, "PermissionError") && !strings.Contains(out, "SecurityError") {
				t.Fatalf("%s failed without a security error; output: %s", tc.name, out)
			}
		})
	}
}

// TestCLIAllowOSGrantsSubprocess verifies the --allow-os opt-in actually works.
func TestCLIAllowOSGrantsSubprocess(t *testing.T) {
	bin := buildBinary(t)
	out, err := runScript(t, bin, "import os\nos.system('echo sandbox-ok')\n", "--allow-os")
	if err != nil {
		t.Fatalf("--allow-os did not permit a subprocess: %v, output: %s", err, out)
	}
}

// TestCLIAllowFSGrantsScopedWrite verifies --allow-fs=<dir> grants writes only
// inside the named directory.
func TestCLIAllowFSGrantsScopedWrite(t *testing.T) {
	bin := buildBinary(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "written.txt")

	src := "f = open('" + target + "', 'w')\nf.write('ok')\nf.close()\nprint('wrote')\n"
	out, err := runScript(t, bin, src, "--allow-fs="+dir)
	if err != nil {
		t.Fatalf("--allow-fs did not permit a scoped write: %v, output: %s", err, out)
	}
	if _, statErr := os.Stat(target); statErr != nil {
		t.Fatalf("file was not written: %v", statErr)
	}
}

// TestCLIAllowAllGrantsEverything documents the escape hatch used for trusted
// local debugging.
func TestCLIAllowAllGrantsEverything(t *testing.T) {
	bin := buildBinary(t)
	out, err := runScript(t, bin, "import os\nos.system('echo allow-all-ok')\n", "--allow-all")
	if err != nil {
		t.Fatalf("--allow-all did not permit a subprocess: %v, output: %s", err, out)
	}
}

// TestCLIHelpDocumentsSandboxFlags ensures the opt-in flags stay discoverable.
func TestCLIHelpDocumentsSandboxFlags(t *testing.T) {
	bin := buildBinary(t)
	cmd := exec.Command(bin, "help")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("help failed: %v", err)
	}
	for _, flag := range []string{"--allow-os", "--allow-net", "--allow-fs", "--allow-all"} {
		if !strings.Contains(string(out), flag) {
			t.Errorf("help output does not document %s", flag)
		}
	}
}
