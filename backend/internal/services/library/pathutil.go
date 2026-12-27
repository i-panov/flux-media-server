package library

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ErrInvalidFilename is returned when a filename contains path separators,
// traversal sequences or control characters.
var ErrInvalidFilename = errors.New("invalid filename")

// ErrInvalidDirname is returned for empty content directory paths.
var ErrInvalidDirname = errors.New("content directory path is empty")

// SanitizeFilename validates a user-supplied filename and returns its base
// name. It rejects names containing path separators, traversal sequences
// and control characters (включая \n\r\t; двоеточие на диске легально
// и не запрещается — его чистят вызывающие, где формат имени важен).
func SanitizeFilename(name string) (string, error) {
	if name == "" {
		return "", ErrInvalidFilename
	}
	if !utf8.ValidString(name) {
		return "", ErrInvalidFilename
	}
	if strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", ErrInvalidFilename
	}
	if strings.ContainsAny(name, "/\\") {
		return "", ErrInvalidFilename
	}
	base := filepath.Base(name)
	if base == "." || base == ".." || base != name {
		return "", ErrInvalidFilename
	}
	return base, nil
}

// IsSubPath reports whether path is inside baseDir after cleaning.
// Both paths should already be absolute for a reliable result.
func IsSubPath(baseDir, path string) bool {
	cleanBase := filepath.Clean(baseDir)
	cleanPath := filepath.Clean(path)
	return cleanPath == cleanBase ||
		strings.HasPrefix(cleanPath, cleanBase+string(filepath.Separator))
}

// ResolveWithinRoots резолвит симлинки и проверяет, что итоговый путь
// лежит внутри одного из корней. Лексический IsSubPath этого не ловит:
// симлинк внутри библиотеки может указывать наружу.
//
// requireExisting=false — для путей, которые ещё не существуют (карантин
// до сохранения): EvalSymlinks падает, и берётся абсолютный путь как есть.
// requireExisting=true — строгий вариант для отдачи файлов: несуществующий
// путь не разрешён. Возвращается резолвнутый путь даже при allowed=false —
// вызывающий решает, нужен ли он.
func ResolveWithinRoots(target string, roots []string, requireExisting bool) (string, bool, error) {
	abs, err := filepath.Abs(target)
	if err != nil {
		return "", false, err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		if requireExisting {
			return "", false, nil
		}
		resolved = abs
	}
	for _, root := range roots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		absRoot, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		resolvedRoot, err := filepath.EvalSymlinks(absRoot)
		if err != nil {
			resolvedRoot = absRoot
		}
		if IsSubPath(resolvedRoot, resolved) {
			return resolved, true, nil
		}
	}
	return resolved, false, nil
}

// ResolveAllowedFile резолвит симлинки и проверяет, что файл остаётся
// внутри одной из разрешённых директорий (строгий вариант: файл обязан
// существовать). Разрешены только файлы с указанным расширением
// (пусто — любое).
func ResolveAllowedFile(paths []string, target, ext string) (string, bool) {
	resolved, allowed, err := ResolveWithinRoots(target, paths, true)
	if err != nil || !allowed {
		return "", false
	}
	if ext != "" && !strings.EqualFold(filepath.Ext(resolved), ext) {
		return "", false
	}
	return resolved, true
}

// ValidateContentDirs проверяет каталоги контента: пустых быть не
// должно, пересекаться и вкладываться друг в друга — тоже (иначе сканер
// проиндексирует карантин как библиотеку, а чистка удалит не то).
// Возвращает первую найденную проблему.
func ValidateContentDirs(named map[string]string) error {
	clean := make(map[string]string, len(named))
	for name, dir := range named {
		if dir == "" {
			return ErrInvalidDirname
		}
		clean[name] = filepath.Clean(dir)
	}
	names := make([]string, 0, len(clean))
	for name := range clean {
		names = append(names, name)
	}
	sort.Strings(names)
	for i := 0; i < len(names); i++ {
		for j := i + 1; j < len(names); j++ {
			a, b := clean[names[i]], clean[names[j]]
			if a == b || IsSubPath(a, b) || IsSubPath(b, a) {
				return fmt.Errorf("content dirs overlap: %s (%s) and %s (%s)", names[i], a, names[j], b)
			}
		}
	}
	return nil
}

// LibraryPathFromName builds a library directory path from a user-supplied
// name, ensuring the result stays inside baseDir.
func LibraryPathFromName(baseDir, name string) (string, error) {
	if name == "" || name == "." || name == ".." {
		return "", ErrInvalidFilename
	}
	if !utf8.ValidString(name) {
		return "", ErrInvalidFilename
	}
	if strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", ErrInvalidFilename
	}
	if strings.ContainsAny(name, "/\\") {
		return "", ErrInvalidFilename
	}
	dirName := strings.ReplaceAll(name, " ", "_")
	p := filepath.Join(baseDir, dirName)
	if !IsSubPath(baseDir, p) {
		return "", ErrInvalidFilename
	}
	return p, nil
}
