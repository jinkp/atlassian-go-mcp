// Package transfer sends local files to the APIs, and saves the files that they
// give.
package transfer

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jinkp/atlassian-go-mcp/internal/atlassian/client"
	"github.com/jinkp/atlassian-go-mcp/internal/localfiles"
)

// MaxBytes is the most that a file can have, to send it or to get it.
var MaxBytes int64 = 100 << 20

// Files transfers the files of one API.
type Files struct {
	API     string // its name, for the errors
	BaseURL string
	Doer    client.HTTPDoer
	Check   func(*http.Response) error // the error of a status, nil if it is good
}

func (f Files) errorf(format string, args ...any) error {
	return fmt.Errorf(f.API+": "+format, args...)
}

// Download saves the file of a path of the API in a folder, and returns the name
// that it has there and its size. name and size are what the API says of it, and
// other is the name for one that has none. It never replaces a file.
func (f Files) Download(ctx context.Context, path string, folder *os.Root, name, other string, size int64) (string, int64, error) {
	if size > MaxBytes {
		return "", 0, f.tooBig(size)
	}
	name = SafeName(name, other)
	if localfiles.IsSecret(name) {
		return "", 0, f.errorf("%s is refused: files with a name like it hold secrets", name)
	}

	exists := f.errorf("%s already exists, and it is not replaced: use another folder", name)
	if _, err := folder.Lstat(name); err == nil {
		return "", 0, exists
	}

	// documented: it redirects to the storage of the files
	ctx = client.AllowReadRedirect(client.AllowSlowTransfer(ctx))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.BaseURL+path, nil)
	if err != nil {
		return "", 0, f.errorf("building request: %w", err)
	}
	resp, err := f.Doer.Do(req)
	if err != nil {
		return "", 0, f.errorf("request failed: %w", err)
	}
	defer resp.Body.Close()
	if err := f.Check(resp); err != nil {
		return "", 0, err
	}

	part := other + "-" + rand.Text() + ".part"
	file, err := folder.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", 0, f.errorf("creating the file: %w", err)
	}
	n, err := io.Copy(file, io.LimitReader(resp.Body, MaxBytes+1))
	if err == nil && n > MaxBytes {
		err = f.tooBig(n)
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", 0, f.errorf("downloading the attachment: %w", errors.Join(err, f.discard(folder, part)))
	}
	// Renaming replaces a file that exists. An empty file takes the name first,
	// which fails if somebody has it, and the rename replaces only that one.
	file, err = folder.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return "", 0, errors.Join(exists, f.discard(folder, part))
	}
	if err != nil {
		return "", 0, f.errorf("creating the file: %w", errors.Join(err, f.discard(folder, part)))
	}
	err = file.Close()
	if err == nil {
		err = folder.Rename(part, name)
	}
	if err != nil {
		return "", 0, f.errorf("naming the file: %w", errors.Join(err, f.discard(folder, part), f.discard(folder, name)))
	}
	return name, n, nil
}

// Upload is the request that sends a file as the field "file" of a form, with the
// name that it has, and the other fields.
func (f Files) Upload(ctx context.Context, method, path string, file *os.File, fields map[string]string) (*http.Request, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, f.errorf("reading the file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, f.errorf("%s is not a file", file.Name())
	}
	if info.Size() > MaxBytes {
		return nil, f.tooBig(info.Size())
	}

	// The form without the file, to send the file from the disk.
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	for name, value := range fields {
		if err := w.WriteField(name, value); err != nil {
			return nil, f.errorf("building the form: %w", err)
		}
	}
	if _, err := w.CreateFormFile("file", filepath.Base(file.Name())); err != nil {
		return nil, f.errorf("building the form: %w", err)
	}
	head := form.Len()
	if err := w.Close(); err != nil {
		return nil, f.errorf("building the form: %w", err)
	}
	body := func() (io.ReadCloser, error) {
		return io.NopCloser(io.MultiReader(bytes.NewReader(form.Bytes()[:head]), io.NewSectionReader(file, 0, info.Size()), bytes.NewReader(form.Bytes()[head:]))), nil
	}
	req, err := http.NewRequestWithContext(client.AllowSlowTransfer(ctx), method, f.BaseURL+path, nil)
	if err != nil {
		return nil, f.errorf("building request: %w", err)
	}
	req.Body, _ = body()
	req.GetBody = body // to send it again after a 429
	req.ContentLength = int64(form.Len()) + info.Size()
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("X-Atlassian-Token", "no-check") // documented: the API refuses it without this
	return req, nil
}

// RemovePart removes a part of a download. The tests change it.
var RemovePart = (*os.Root).Remove

// discard removes a file that a download created, or says that it stays.
func (f Files) discard(folder *os.Root, name string) error {
	if err := RemovePart(folder, name); err != nil {
		return fmt.Errorf("%s stays in the folder, incomplete: %w", name, err)
	}
	return nil
}

func (f Files) tooBig(size int64) error {
	return f.errorf("the file is too big: %d bytes, and the limit is %d", size, MaxBytes)
}

const maxNameBytes = 200

var deviceName = regexp.MustCompile(`(?i)^(con|prn|aux|nul|conin\$|conout\$|com[0-9¹²³]|lpt[0-9¹²³])\s*(\.|$)`)

// SafeName is the last part of name as a file name that is valid in Windows,
// Linux and macOS, or other when nothing of it is left.
func SafeName(name, other string) string {
	name = strings.ToValidUTF8(name, "")
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}
		return r
	}, name)
	ext := filepath.Ext(name)
	if len(ext) > 20 {
		ext = ""
	}
	if len(name) > maxNameBytes {
		n := maxNameBytes - len(ext)
		for !utf8.RuneStart(name[n]) {
			n--
		}
		name = name[:n] + ext
	}
	name = strings.TrimRight(strings.TrimSpace(name), ". ") // Windows drops them
	if name == "" {
		return other
	}
	if deviceName.MatchString(name) || name[0] == '.' && !localfiles.IsSecret(name) { // or a hidden file that configures a program
		name = "_" + name
	}
	return name
}
