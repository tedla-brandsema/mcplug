package main

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed web/index.html web/assets/*
var webFiles embed.FS

func frontendHandler() http.Handler {
	files, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err)
	}
	static := http.FileServerFS(files)
	index := func(w http.ResponseWriter, r *http.Request) {
		page := r.Clone(r.Context())
		page.URL.Path, page.URL.RawPath = "/", ""
		static.ServeHTTP(w, page)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /assets/", static)
	mux.HandleFunc("GET /{$}", index)
	mux.HandleFunc("GET /groups/{group}", index)
	mux.HandleFunc("GET /cli-tools", index)
	mux.HandleFunc("GET /cli-tools/", index)
	return mux
}
