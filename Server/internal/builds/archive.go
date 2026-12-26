package builds

import (
	"archive/tar"
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
)

const (
	// maxFiles and maxUnpackedBytes stop a small archive from unpacking
	// into something that fills the server's disk.
	maxFiles                = 10000
	maxUnpackedBytes uint64 = 1 << 30
	maxComposeBytes         = 64 << 10
)

// archive is a checked upload. Nothing in it is ever unpacked on the server:
// its files are streamed to Docker as a tar.
type archive struct {
	zip        *zip.ReadCloser
	files      map[string]*zip.File // by path inside the build folder
	dockerfile string
	compose    compose
}

func (a *archive) Close() error { return a.zip.Close() }

// openArchive checks an uploaded .zip and finds its build folder. Errors
// caused by the archive wrap ErrInvalidInput.
func openArchive(name string) (_ *archive, err error) {
	reader, err := zip.OpenReader(name)
	if errors.Is(err, zip.ErrFormat) || errors.Is(err, zip.ErrAlgorithm) {
		return nil, invalid("the file is not a .zip archive")
	}
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = reader.Close()
		}
	}()

	files, err := checkFiles(reader.File)
	if err != nil {
		return nil, err
	}
	files = withoutWrapper(files)

	a := &archive{zip: reader, compose: compose{context: ".", dockerfile: "Dockerfile"}}
	var found []string
	for _, candidate := range composeNames {
		if files[candidate] != nil {
			found = append(found, candidate)
		}
	}
	switch len(found) {
	case 0:
	case 1:
		raw, err := readSmall(files[found[0]], maxComposeBytes)
		if err != nil {
			return nil, err
		}
		if a.compose, err = parseCompose(found[0], raw); err != nil {
			return nil, err
		}
	default:
		return nil, invalid("the archive has more than one compose file: %s", strings.Join(found, ", "))
	}

	folder, ok := cleanPath(a.compose.context)
	if !ok {
		return nil, invalid("the build folder %q must be inside the archive", a.compose.context)
	}
	if a.dockerfile, ok = cleanPath(a.compose.dockerfile); !ok {
		return nil, invalid("the Dockerfile %q must be inside the build folder", a.compose.dockerfile)
	}
	a.files = inside(files, folder)
	if f := a.files[a.dockerfile]; f == nil || f.FileInfo().IsDir() {
		return nil, invalid("the archive has no %s", path.Join(folder, a.dockerfile))
	}
	return a, nil
}

// checkFiles refuses anything but ordinary files and folders that stay
// inside the archive.
func checkFiles(list []*zip.File) (map[string]*zip.File, error) {
	if len(list) > maxFiles {
		return nil, invalid("the archive has more than %d files", maxFiles)
	}
	files := make(map[string]*zip.File, len(list))
	var total uint64
	for _, f := range list {
		// Some Windows tools write backslashes.
		raw := strings.ReplaceAll(f.Name, `\`, "/")
		if strings.HasPrefix(raw, "__MACOSX/") || path.Base(raw) == ".DS_Store" {
			continue // added by macOS
		}
		name, ok := cleanPath(raw)
		mode := f.Mode()
		switch {
		case !ok:
			return nil, invalid("the archive has an unsafe path: %q", f.Name)
		case !mode.IsRegular() && !mode.IsDir():
			return nil, invalid("the archive has a link or special file, which is not allowed: %q", f.Name)
		case f.Flags&1 != 0:
			return nil, invalid("the archive is password protected")
		case name == ".":
			continue
		case files[name] != nil:
			return nil, invalid("the archive has %q twice", name)
		}
		if total += f.UncompressedSize64; f.UncompressedSize64 > maxUnpackedBytes || total > maxUnpackedBytes {
			return nil, invalid("the archive is larger than %d MB when unpacked", maxUnpackedBytes>>20)
		}
		files[name] = f
	}
	return files, nil
}

// cleanPath normalizes a relative path, reporting whether it stays inside
// the folder it is relative to.
func cleanPath(name string) (string, bool) {
	if strings.ContainsRune(name, 0) || path.IsAbs(name) || slices.Contains(strings.Split(name, "/"), "..") {
		return "", false
	}
	return path.Clean(name), true
}

// withoutWrapper drops the single top folder made by zipping a folder
// rather than its contents.
func withoutWrapper(files map[string]*zip.File) map[string]*zip.File {
	top := ""
	for name, f := range files {
		first, _, nested := strings.Cut(name, "/")
		if !nested && !f.FileInfo().IsDir() || top != "" && first != top {
			return files
		}
		top = first
	}
	return inside(files, top)
}

func inside(files map[string]*zip.File, folder string) map[string]*zip.File {
	if folder == "." || folder == "" {
		return files
	}
	out := map[string]*zip.File{}
	for name, f := range files {
		if rest, ok := strings.CutPrefix(name, folder+"/"); ok {
			out[rest] = f
		}
	}
	return out
}

// writeTar streams the build folder to Docker. Every file is executable, as
// the Docker command line does on Windows: archives made there carry no
// permissions, and a start script would otherwise fail.
func (a *archive) writeTar(w io.Writer) error {
	out := tar.NewWriter(w)
	names := make([]string, 0, len(a.files))
	for name := range a.files {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		f := a.files[name]
		header := &tar.Header{Name: name, Mode: 0o755, ModTime: f.Modified, Format: tar.FormatPAX}
		if f.FileInfo().IsDir() {
			header.Typeflag, header.Name = tar.TypeDir, name+"/"
			if err := out.WriteHeader(header); err != nil {
				return err
			}
			continue
		}
		extra := ""
		if name == a.dockerfile {
			extra = envLines(a.compose.env)
		}
		header.Typeflag, header.Size = tar.TypeReg, int64(f.UncompressedSize64)+int64(len(extra))
		if err := out.WriteHeader(header); err != nil {
			return err
		}
		if err := copyFile(out, f); err != nil {
			return fmt.Errorf("read %s from the archive: %w", name, err)
		}
		if _, err := io.WriteString(out, extra); err != nil {
			return err
		}
	}
	return out.Close()
}

func copyFile(w io.Writer, f *zip.File) error {
	body, err := f.Open()
	if err != nil {
		return err
	}
	defer body.Close()
	// The declared size was checked against the limits, so no more than
	// that is ever copied.
	n, err := io.Copy(w, io.LimitReader(body, int64(f.UncompressedSize64)))
	if err == nil && uint64(n) != f.UncompressedSize64 {
		err = io.ErrUnexpectedEOF
	}
	return err
}

func readSmall(f *zip.File, limit uint64) ([]byte, error) {
	if f.UncompressedSize64 > limit {
		return nil, invalid("%s is too large", path.Base(f.Name))
	}
	var b strings.Builder
	if err := copyFile(&b, f); err != nil {
		return nil, invalid("%s could not be read from the archive", path.Base(f.Name))
	}
	return []byte(b.String()), nil
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidInput}, args...)...)
}
