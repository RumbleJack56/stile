package daemon

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

const (
	apiPrefix  = "/api/"
	indexName  = "index.html"
	notBuilt   = "the web UI is not built into this binary: run `make web`, then `make build`"
	uiRootPath = "/"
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
		if info, err := fs.Stat(files, name); name == "" || err != nil || info.IsDir() {
			req.URL.Path = uiRootPath
		}
		fileServer.ServeHTTP(w, req)
	})
}
