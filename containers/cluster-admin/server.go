package main

import (
	"context"
	"embed"
	_ "embed"
	"encoding/json/v2"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
)

//go:embed static
var staticFS embed.FS

type emptyResponse struct{}

type workloadsResponse struct {
	Items []abstractWorkload
}

type listJobsResponse struct {
	Items []abstractJob
}

type kubeConfigRequest struct {
	KubeConfig string
}

type buildRequest struct {
	kubeConfigRequest
	Kind      string
	Name      string
	Namespace string
}

func createServer() {
	staticSubFS, _ := fs.Sub(staticFS, "static")

	http.HandleFunc("POST /api/start-build", createAPIHandleFunc(func(ctx context.Context, req buildRequest) (*emptyResponse, error) {
		clientset, err := createClientset(req.KubeConfig)
		if err != nil {
			return nil, err
		}

		if err := requestBuildJob(ctx, clientset, abstractWorkload{
			Kind:      req.Kind,
			Name:      req.Name,
			Namespace: req.Namespace,
		}); err != nil {
			return nil, err
		}

		return nil, nil
	}))

	http.HandleFunc("POST /api/list-workloads", createAPIHandleFunc(func(ctx context.Context, req kubeConfigRequest) (*workloadsResponse, error) {
		clientset, err := createClientset(req.KubeConfig)
		if err != nil {
			return nil, err
		}

		workloads, err := listWorkloads(ctx, clientset)
		if err != nil {
			return nil, err
		}

		return &workloadsResponse{Items: workloads}, nil
	}))

	http.HandleFunc("POST /api/list-jobs", createAPIHandleFunc(func(ctx context.Context, req kubeConfigRequest) (*listJobsResponse, error) {
		clientset, err := createClientset(req.KubeConfig)
		if err != nil {
			return nil, err
		}

		jobs, err := listAbstractJobs(ctx, clientset)
		if err != nil {
			return nil, err
		}

		return &listJobsResponse{
			Items: jobs,
		}, nil
	}))

	http.HandleFunc("POST /api/job/logs/{name}", func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		p := r.URL.Path

		var req kubeConfigRequest
		if err := json.Unmarshal(b, &req); err != nil {
			log.Println(fmt.Errorf("(%s) リクエストのパースに失敗: %w", p, err))
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		clientset, err := createClientset(req.KubeConfig)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		name := r.PathValue("name")
		if err := tailBuildJobLog(r.Context(), clientset, name, w); err != nil {
			log.Println(err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
	})

	http.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Content-Security-Policy", "default-src 'none'; script-src 'self' ; connect-src 'self' ; style-src 'self' ")

		http.FileServerFS(staticSubFS).ServeHTTP(w, r)
	})

	log.Println("listening")
	http.ListenAndServe(":8080", nil)
}

func createAPIHandleFunc[Req any, Res any](
	f func(ctx context.Context, req Req) (*Res, error),
) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		p := r.URL.Path

		var req Req
		if err := json.Unmarshal(b, &req); err != nil {
			log.Println(fmt.Errorf("(%s) リクエストのパースに失敗: %w", p, err))
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		res, err := f(r.Context(), req)
		if err != nil {
			log.Println(fmt.Errorf("(%s) リクエストの処理に失敗: %w", p, err))
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		if err := json.MarshalWrite(w, res); err != nil {
			log.Println(fmt.Errorf("(%s) レスポンスのエンコードに失敗: %w", p, err))
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
	}
}
