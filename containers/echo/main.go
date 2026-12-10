package main

import (
	"fmt"
	"net/http"
	"time"
	_ "time/tzdata"
)

func main() {
	loc, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		panic(err)
	}

	http.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		now := time.Now().In(loc)
		xEnvoyExternalAddress := r.Header.Get("X-Envoy-External-Address")

		fmt.Fprintf(w, "[%s] %s", now, xEnvoyExternalAddress)
	})

	http.ListenAndServe(":8080", nil)
}
