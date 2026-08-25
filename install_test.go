package slick_test

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInstallScript(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the installer supports Linux only")
	}
	installScript, err := filepath.Abs("install.sh")
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		machine string
		arch    string
	}{
		{machine: "x86_64", arch: "amd64"},
		{machine: "aarch64", arch: "arm64"},
	} {
		t.Run(test.arch, func(t *testing.T) {
			root := t.TempDir()
			binary := []byte("slick " + test.arch)
			release, mockBin := installerFixture(t, root, test.arch, binary)
			home := filepath.Join(root, "home")

			output, code := runInstallScript(t, installScript, mockBin, release, home, test.machine, "")
			installed := filepath.Join(home, ".local", "bin", "slick")
			content, err := os.ReadFile(installed)
			if err != nil {
				t.Fatalf("install failed with exit %d: %s", code, output)
			}
			info, err := os.Stat(installed)
			if err != nil {
				t.Fatal(err)
			}
			if code != 0 || string(content) != string(binary) || info.Mode().Perm() != 0o755 {
				t.Fatalf("exit %d, mode %o, content %q, output %q", code, info.Mode().Perm(), content, output)
			}
		})
	}

	t.Run("checksum failure preserves existing install", func(t *testing.T) {
		root := t.TempDir()
		release, mockBin := installerFixture(t, root, "amd64", []byte("new slick"))
		asset := filepath.Join(release, "slick-linux-amd64.tar.gz")
		file, err := os.OpenFile(asset, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.WriteString("corrupt"); err != nil {
			file.Close()
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}

		installDir := filepath.Join(root, "bin")
		writeFile(t, filepath.Join(installDir, "slick"), "existing slick")
		output, code := runInstallScript(t, installScript, mockBin, release, filepath.Join(root, "home"), "x86_64", installDir)
		content, err := os.ReadFile(filepath.Join(installDir, "slick"))
		if err != nil {
			t.Fatal(err)
		}
		if code == 0 || string(content) != "existing slick" {
			t.Fatalf("exit %d, content %q, output %q", code, content, output)
		}
	})

	for _, test := range []struct {
		name    string
		os      string
		machine string
		want    string
	}{
		{name: "operating system", os: "Darwin", machine: "x86_64", want: "only Linux is supported"},
		{name: "architecture", os: "Linux", machine: "riscv64", want: "unsupported architecture: riscv64"},
	} {
		t.Run("rejects unsupported "+test.name, func(t *testing.T) {
			root := t.TempDir()
			release, mockBin := installerFixture(t, root, "amd64", []byte("slick"))
			output, code := runInstallScriptWithOS(t, installScript, mockBin, release, filepath.Join(root, "home"), test.os, test.machine, "")
			if code == 0 || !strings.Contains(output, test.want) {
				t.Fatalf("exit %d, output %q", code, output)
			}
		})
	}
}

func installerFixture(t *testing.T, root, arch string, binary []byte) (string, string) {
	t.Helper()
	release := filepath.Join(root, "release")
	mockBin := filepath.Join(root, "mock-bin")
	if err := os.MkdirAll(release, 0o755); err != nil {
		t.Fatal(err)
	}
	asset := "slick-linux-" + arch + ".tar.gz"
	archivePath := filepath.Join(release, asset)
	writeInstallerArchive(t, archivePath, binary)
	archive, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(release, "checksums.txt"), fmt.Sprintf("%x  %s\n", sha256.Sum256(archive), asset))
	writeFile(t, filepath.Join(mockBin, "curl"), `#!/bin/sh
out=
url=
while [ "$#" -gt 0 ]; do
  case "$1" in
    -o) out=$2; shift 2 ;;
    -*) shift ;;
    *) url=$1; shift ;;
  esac
done
cp "$MOCK_RELEASE_DIR/${url##*/}" "$out"
`)
	writeFile(t, filepath.Join(mockBin, "uname"), `#!/bin/sh
case "$1" in
  -s) printf '%s\n' "$MOCK_OS" ;;
  -m) printf '%s\n' "$MOCK_ARCH" ;;
  *) exit 2 ;;
esac
`)
	for _, name := range []string{"curl", "uname"} {
		if err := os.Chmod(filepath.Join(mockBin, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return release, mockBin
}

func writeInstallerArchive(t *testing.T, name string, binary []byte) {
	t.Helper()
	file, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	compressed := gzip.NewWriter(file)
	archive := tar.NewWriter(compressed)
	if err := archive.WriteHeader(&tar.Header{Name: "slick", Mode: 0o755, Size: int64(len(binary))}); err != nil {
		t.Fatal(err)
	}
	if _, err := archive.Write(binary); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func runInstallScript(t *testing.T, script, mockBin, release, home, machine, installDir string) (string, int) {
	t.Helper()
	return runInstallScriptWithOS(t, script, mockBin, release, home, "Linux", machine, installDir)
}

func runInstallScriptWithOS(t *testing.T, script, mockBin, release, home, operatingSystem, machine, installDir string) (string, int) {
	t.Helper()
	command := exec.Command("sh", script)
	command.Env = []string{
		"HOME=" + home,
		"MOCK_ARCH=" + machine,
		"MOCK_OS=" + operatingSystem,
		"MOCK_RELEASE_DIR=" + release,
		"PATH=" + mockBin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"SLICK_VERSION=v0.1.0",
	}
	if installDir != "" {
		command.Env = append(command.Env, "SLICK_INSTALL_DIR="+installDir)
	}
	output, err := command.CombinedOutput()
	if err == nil {
		return string(output), 0
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("run installer: %v\n%s", err, output)
	}
	return string(output), exit.ExitCode()
}
