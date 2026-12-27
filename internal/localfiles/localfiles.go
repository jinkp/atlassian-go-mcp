// Package localfiles limits the files of this computer that a tool can send or
// write. What a tool reads from Jira can ask an agent for a file, so the limit
// cannot be only a sentence in the description of the tool.
package localfiles

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// EnvDirs is the variable with more folders, separated as in PATH.
const EnvDirs = "ATLASSIAN_UPLOAD_DIRS"

// Dirs are the folders whose files can be used.
type Dirs struct {
	dirs  []string
	wrong []string // the entries of the variable that do not count, with the reason
}

// New allows the folder where the program started and the ones of list, which has
// the form of EnvDirs. A start in the home, above it, or in the root of a disk is
// not a folder that somebody chose: it allows nothing.
func New(start, list string) *Dirs {
	d := &Dirs{}
	if s, err := realFolder(start); err == nil && filepath.Dir(s) != s && !holdsHome(s) {
		d.dirs = append(d.dirs, s)
	}
	for _, dir := range filepath.SplitList(list) {
		if dir == "" {
			continue
		}
		real, err := realFolder(dir)
		if err != nil {
			d.wrong = append(d.wrong, fmt.Sprintf("%q (%v)", dir, err))
			continue
		}
		d.dirs = append(d.dirs, real)
	}
	return d
}

func realFolder(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("it is not a whole path")
	}
	real, err := resolve(path, func(string) bool { return true })
	if errors.Is(err, os.ErrNotExist) {
		return "", errors.New("it does not exist")
	}
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(real); err != nil {
		return "", err
	} else if !info.IsDir() {
		return "", errors.New("it is not a folder")
	}
	return real, nil
}

func holdsHome(dir string) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return true
	}
	if home, err = realFolder(home); err != nil {
		return true
	}
	_, ok := below(dir, home)
	return ok
}

// Open opens a file below the folders, by its whole path. It must not look like
// one that holds secrets.
func (d *Dirs) Open(path string) (*os.File, error) {
	real, dir, rel, err := d.find(path)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir) // a link that somebody puts now cannot leave it
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if info, err := root.Lstat(rel); err != nil { // before opening: a pipe would wait
		return nil, err
	} else if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a file", path)
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	found, err := hasPrivateKey(f)
	if found {
		err = secret(real)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// Folder opens a folder that is one of the folders or is below them, and returns
// its real path too.
func (d *Dirs) Folder(path string) (*os.Root, string, error) {
	real, dir, rel, err := d.find(path)
	if err != nil {
		return nil, "", err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, "", err
	}
	defer root.Close()
	folder, err := root.OpenRoot(rel)
	if err != nil {
		return nil, "", fmt.Errorf("%s is not a folder: %w", path, err)
	}
	return folder, real, nil
}

// find is the real path of a path, the folder that it is below, and the path from it.
func (d *Dirs) find(path string) (real, dir, rel string, err error) {
	if !filepath.IsAbs(path) {
		return "", "", "", fmt.Errorf("%q is not a whole path", path)
	}
	path = filepath.Clean(path)
	if strings.Contains(path[len(filepath.VolumeName(path)):], ":") && runtime.GOOS == "windows" {
		return "", "", "", fmt.Errorf("%q is not the path of a file", path)
	}
	real, err = resolve(path, func(p string) bool { _, _, ok := d.holds(p); return ok })
	if err != nil {
		if _, _, ok := d.holds(path); !ok { // do not say what exists outside
			err = d.outside(path)
		}
		return "", "", "", err
	}
	dir, rel, ok := d.holds(real)
	if !ok {
		return "", "", "", d.outside(path)
	}
	if IsSecret(real) {
		return "", "", "", secret(path)
	}
	return real, dir, rel, nil
}

func (d *Dirs) holds(path string) (dir, rel string, ok bool) {
	for _, dir := range d.dirs {
		if rel, ok := below(dir, path); ok {
			return dir, rel, true
		}
	}
	return "", "", false
}

func below(dir, path string) (string, bool) {
	rel, err := filepath.Rel(dir, path)
	return rel, err == nil && filepath.IsLocal(rel)
}

func (d *Dirs) outside(path string) error {
	allowed := "none"
	if len(d.dirs) > 0 {
		allowed = strings.Join(d.dirs, ", ")
	}
	wrong := ""
	if len(d.wrong) > 0 {
		wrong = ". These entries of the variable do not count: " + strings.Join(d.wrong, ", ")
	}
	return fmt.Errorf("%s is outside the folders that this server can use (%s). The user can add its folder to the variable %s and start the server again%s", path, allowed, EnvDirs, wrong)
}

func secret(path string) error {
	return fmt.Errorf("%s is refused: files like it hold secrets, such as keys or credentials", path)
}

const (
	blockBytes   = 256 << 10
	overlapBytes = 256 // more than the longest header of a key, also in UTF-16
)

// hasPrivateKey searches the whole file, without moving where it is read from.
func hasPrivateKey(f *os.File) (bool, error) {
	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	buf := make([]byte, overlapBytes+blockBytes)
	for at := int64(0); at < info.Size(); at += blockBytes {
		start := max(0, at-overlapBytes)
		n, err := f.ReadAt(buf[:at-start+blockBytes], start)
		if err != nil && err != io.EOF {
			return false, err
		}
		// without the zeros, a text in UTF-16 reads as the others
		block := bytes.ReplaceAll(buf[:n], []byte{0}, nil)
		if (bytes.Contains(block, []byte("PRIVATE KEY")) || bytes.Contains(block, []byte("PuTTY-User"))) && privateKey.Match(block) {
			return true, nil
		}
	}
	return false, nil
}

const maxLinks = 40

// resolve follows every link of a path. filepath.EvalSymlinks does not follow the
// junctions of Windows, but it does give the long names in their real case. A path
// of the network is not touched unless known says so: Windows would send the
// credentials of the user to that computer.
func resolve(path string, known func(string) bool) (string, error) {
	path = filepath.Clean(path)
	for range maxLinks {
		next, err := followOne(path, known)
		if err != nil {
			return "", err
		}
		if next == path {
			return filepath.EvalSymlinks(path)
		}
		path = next
	}
	return "", fmt.Errorf("%s has too many links", path)
}

func followOne(path string, known func(string) bool) (string, error) {
	vol := filepath.VolumeName(path)
	if len(vol) > 2 && !known(path) {
		return "", fmt.Errorf("%s is a path of the network", path)
	}
	sep := string(filepath.Separator)
	at := vol + sep
	parts := strings.Split(strings.Trim(path[len(vol):], sep), sep)
	for i, part := range parts {
		here := filepath.Join(at, part)
		if _, err := os.Lstat(here); err != nil {
			return "", err
		}
		target, err := os.Readlink(here)
		if err != nil { // it is not a link
			at = here
			continue
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(at, target)
		}
		return filepath.Join(append([]string{target}, parts[i+1:]...)...), nil
	}
	return path, nil
}

var (
	secretFolders = []string{".git", ".ssh", ".atlassian", ".aws"}
	secretNames   = regexp.MustCompile(`^(\.env.*|.*\.env|id_(rsa|dsa|ecdsa|ed25519)[^.]*|.*\.(pem|key|ppk|pfx|p12|jks|keystore))$`)
	// Anywhere in a line: a key can be a value of a JSON or YAML file.
	privateKey = regexp.MustCompile(`(-----BEGIN [A-Z0-9 ]{0,40}PRIVATE KEY( BLOCK)?-----|PuTTY-User-Key-File-)`)
)

// IsSecret says whether the name of a file, or of a folder of its path, is one of
// those that hold secrets.
func IsSecret(path string) bool {
	for _, part := range strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == filepath.Separator }) {
		part = strings.TrimRight(strings.ToLower(part), ". ") // Windows drops them
		for _, name := range secretFolders {
			if part == name {
				return true
			}
		}
		if secretNames.MatchString(part) {
			return true
		}
	}
	return false
}
