package localfiles_test

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/jinkp/atlassian-go-mcp/internal/localfiles"
)

func write(t *testing.T, text string, parts ...string) string {
	t.Helper()
	p := filepath.Join(parts...)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// linkFolder is a link to a folder: a junction in Windows, which needs no permission.
func linkFolder(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func setHome(t *testing.T, home string) {
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}

func TestOpenOnlyBelowTheFolders(t *testing.T) {
	setHome(t, t.TempDir())
	start, extra, out := t.TempDir(), t.TempDir(), t.TempDir()
	in := write(t, "in", start, "docs", "a.txt")
	more := write(t, "more", extra, "b.txt")
	secret := write(t, "secret", out, "c.txt")
	beside := write(t, "x", start+"-other", "d.txt") // the same start of the name
	linkFolder(t, out, filepath.Join(start, "link"))
	linkFolder(t, filepath.Join(start, "docs"), filepath.Join(start, "inner"))
	dirs := localfiles.New(start, extra)

	for path, want := range map[string]string{in: "in", more: "more", filepath.Join(start, "inner", "a.txt"): "in"} {
		f, err := dirs.Open(path)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		b, _ := io.ReadAll(f)
		f.Close()
		if string(b) != want {
			t.Errorf("%s: %q", path, b)
		}
	}
	for _, path := range []string{secret, beside, filepath.Join(start, "link", "c.txt"), start + "/docs/../../" + filepath.Base(out) + "/c.txt", filepath.Join(out, "none.txt")} {
		f, err := dirs.Open(path)
		if err == nil {
			f.Close()
		}
		if err == nil || !strings.Contains(err.Error(), localfiles.EnvDirs) {
			t.Errorf("%s: %v", path, err)
		}
	}
	for path, want := range map[string]string{"docs/a.txt": "whole path", "": "whole path", filepath.Join(start, "docs"): "not a file", filepath.Join(start, "none"): "none"} {
		if _, err := dirs.Open(path); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", path, err)
		}
	}
}

func TestSecretsAreAlwaysRefused(t *testing.T) {
	setHome(t, t.TempDir())
	start := t.TempDir()
	dirs := localfiles.New(start, start)
	for _, name := range []string{".env", ".env.local", ".ENV", ".envrc", "x/credentials.env", ".git/config", "a/.ssh/config", ".atlassian/x.txt", ".AWS/credentials",
		"id_rsa", "id_ed25519", "id_ecdsa_work", "server.pem", "server.KEY", "a.pfx", "a.p12", "a.ppk", "a.jks"} {
		if _, err := dirs.Open(write(t, "x", start, name)); err == nil || !strings.Contains(err.Error(), "secrets") {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, text := range []string{"-----BEGIN OPENSSH PRIVATE KEY-----\nabc", "note\r\n-----BEGIN PRIVATE KEY-----\n", "PuTTY-User-Key-File-3: ssh-ed25519",
		`{"type": "service_account", "private_key": "-----BEGIN PRIVATE KEY-----\nabc"}`, "key: -----BEGIN RSA PRIVATE KEY-----"} {
		if _, err := dirs.Open(write(t, text, start, "notes.txt")); err == nil || !strings.Contains(err.Error(), "secrets") {
			t.Errorf("%q: %v", text, err)
		}
	}
	for _, name := range []string{"environment.txt", "id_card.png", "github.txt", "id_rsa.pub"} {
		f, err := dirs.Open(write(t, "text", start, name))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if b, _ := io.ReadAll(f); string(b) != "text" { // from its start
			t.Errorf("%s: %q", name, b)
		}
		f.Close()
	}
	// a link with another name does not hide it
	if err := os.MkdirAll(filepath.Join(start, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, "x", start, ".ssh", "known.txt")
	linkFolder(t, filepath.Join(start, ".ssh"), filepath.Join(start, "plain"))
	if _, err := dirs.Open(filepath.Join(start, "plain", "known.txt")); err == nil {
		t.Error("a link hid .ssh")
	}
	if runtime.GOOS == "windows" {
		for _, name := range []string{".env::$DATA", ".env.", ".env ", "ENV~1", `x\CREDEN~1.ENV`} {
			if f, err := dirs.Open(start + `\` + name); err == nil {
				f.Close()
				t.Errorf("%s was opened", name)
			}
		}
	}
}

func TestTheHomeAndTheRootAreNoFolder(t *testing.T) {
	home := filepath.Join(t.TempDir(), "users", "ana")
	file := write(t, "x", home, "a.txt")
	setHome(t, home)
	root := filepath.VolumeName(home) + string(os.PathSeparator)
	linkFolder(t, home, filepath.Join(filepath.Dir(home), "link"))
	for _, start := range []string{home, filepath.Dir(home), root, "", "relative", filepath.Join(filepath.Dir(home), "link")} {
		if _, err := localfiles.New(start, "").Open(file); err == nil || !strings.Contains(err.Error(), localfiles.EnvDirs) {
			t.Errorf("started in %q: %v", start, err)
		}
	}
	// a folder below the home is one, and so is what the variable names
	project := write(t, "x", home, "project", "b.txt")
	for _, dirs := range []*localfiles.Dirs{localfiles.New(filepath.Dir(project), ""), localfiles.New(home, "relative"+string(os.PathListSeparator)+filepath.Dir(project))} {
		f, err := dirs.Open(project)
		if err != nil {
			t.Error(err)
			continue
		}
		f.Close()
	}
}

func TestFolder(t *testing.T) {
	setHome(t, t.TempDir())
	start, out := t.TempDir(), t.TempDir()
	file := write(t, "x", start, "docs", "a.txt")
	write(t, "x", start, ".git", "hooks", "x")
	linkFolder(t, out, filepath.Join(start, "link"))
	dirs := localfiles.New(start, "")
	for _, p := range []string{start, filepath.Dir(file)} {
		root, path, err := dirs.Folder(p)
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		a, _ := os.Stat(p)
		if b, err := os.Stat(path); err != nil || !os.SameFile(a, b) {
			t.Errorf("%s: %s", p, path)
		}
		if err := root.WriteFile("new.txt", []byte("x"), 0o600); err != nil {
			t.Error(err)
		}
		root.Close()
		if _, err := os.Stat(filepath.Join(p, "new.txt")); err != nil {
			t.Error(err)
		}
	}
	for _, p := range []string{out, filepath.Join(start, "link"), filepath.Join(start, ".git", "hooks"), file, filepath.Join(start, "none"), "docs"} {
		if root, _, err := dirs.Folder(p); err == nil {
			root.Close()
			t.Errorf("%s was accepted", p)
		}
	}
}

func TestAKeyIsFoundInTheWholeFile(t *testing.T) {
	setHome(t, t.TempDir())
	start := t.TempDir()
	dirs := localfiles.New(start, "")
	const key = "-----BEGIN OPENSSH PRIVATE KEY-----"
	wide := strings.Join(strings.Split(key, ""), "\x00") + "\x00" // UTF-16, as PowerShell writes
	for _, before := range []int{0, 64<<10 + 1, localfiles.BlockBytes - 1, localfiles.BlockBytes - 20, localfiles.BlockBytes - len(key), localfiles.BlockBytes - 10, localfiles.BlockBytes, 3*localfiles.BlockBytes - 30} {
		for _, text := range []string{key, wide} {
			if _, err := dirs.Open(write(t, strings.Repeat("x", before)+text+"\nabc", start, "big.log")); err == nil || !strings.Contains(err.Error(), "secrets") {
				t.Errorf("after %d bytes: %v", before, err)
			}
		}
	}
	text := strings.Repeat("the PRIVATE KEY is not here\n", 40_000)
	f, err := dirs.Open(write(t, text, start, "big.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if b, _ := io.ReadAll(f); string(b) != text {
		t.Errorf("read %d bytes of %d", len(b), len(text))
	}
}

func TestTheRefusalNamesTheEntriesThatDoNotCount(t *testing.T) {
	setHome(t, t.TempDir())
	good, missing := t.TempDir(), filepath.Join(t.TempDir(), "gone")
	file := write(t, "x", t.TempDir(), "a.txt")
	sep := string(os.PathListSeparator)
	_, err := localfiles.New("", strings.Join([]string{good, "relative", missing, file, ""}, sep)).Open(file)
	if err == nil {
		t.Fatal("it was opened")
	}
	for _, want := range []string{`"relative" (it is not a whole path)`, strconv.Quote(missing) + " (it does not exist)", strconv.Quote(file) + " (it is not a folder)"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%v lacks %s", err, want)
		}
	}
	if strings.Contains(err.Error(), `""`) || strings.Contains(err.Error(), strconv.Quote(good)) {
		t.Errorf("%v", err)
	}
	if _, err := localfiles.New("", good+sep).Open(file); err == nil || strings.Contains(err.Error(), "do not count") {
		t.Errorf("%v", err)
	}
}
