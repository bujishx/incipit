package storage

import (
	"path/filepath"
	"runtime"
	"strings"
)

// sqliteFileDSN formats path as a SQLite file: URI with query parameters,
// escaping characters (?, #, %) that SQLite's URI parser interprets specially.
func sqliteFileDSN(path, query string) string {
	return sqliteFileDSNFor(path, query, runtime.GOOS)
}

func sqliteFileDSNFor(path, query, goos string) string {
	var slash string
	if goos == "windows" {
		slash = strings.ReplaceAll(path, `\`, `/`)
	} else {
		slash = filepath.ToSlash(path)
	}
	escaped := escapeSQLiteURIPath(slash)
	var dsn string
	if strings.HasPrefix(escaped, "//") {
		// Windows UNC paths (//server/share/...) require an empty authority: file:////server/share/...
		dsn = "file://" + escaped
	} else {
		dsn = "file:" + escaped
	}
	if query != "" {
		dsn += "?" + query
	}
	return dsn
}

func escapeSQLiteURIPath(p string) string {
	var b strings.Builder
	b.Grow(len(p))
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '%':
			b.WriteString("%25")
		case '?':
			b.WriteString("%3F")
		case '#':
			b.WriteString("%23")
		default:
			b.WriteByte(p[i])
		}
	}
	return b.String()
}
