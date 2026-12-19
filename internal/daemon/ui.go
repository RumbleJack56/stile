package daemon

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

const (
	apiPrefix    = "/api/"
	assetsPrefix = "assets/"
	pagesPrefix  = "p/"
	indexName    = "index.html"
	notBuilt     = "the web UI is not built into this binary: run `make web`, then `make build`"
	uiRootPath   = "/"
	revalidate   = "no-cache"
	immutable    = "public, max-age=31536000, immutable"
)

func uiHandler(files fs.FS) http.Handler {
	fileServer := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, apiPrefix) {
			http.NotFound(w, req)
			return
		}
		if _, err := fs.Stat(files, indexName); err != nil {
			http.Error(w, notBuilt, http.StatusServiceUnavailable)
			return
		}

		name := strings.TrimPrefix(path.Clean(req.URL.Path), "/")
		info, err := fs.Stat(files, name)
		isFile := name != "" && err == nil && !info.IsDir()
		isPage := name == "" || strings.HasPrefix(name, pagesPrefix)
		if !isFile && !isPage {
			http.NotFound(w, req)
			return
		}
		if !isFile {
			req.URL.Path = uiRootPath
		}
		w.Header().Set("Cache-Control", revalidate)
		if isFile && strings.HasPrefix(name, assetsPrefix) {
			w.Header().Set("Cache-Control", immutable)
		}
		fileServer.ServeHTTP(w, req)
	})
}
