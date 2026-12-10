package main

import (
	"log"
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
		xForwardedFor := r.Header.Get("X-Forwarded-For")
		xEnvoyExternalAddress := r.Header.Get("X-Envoy-External-Address")

		log.Println(now, xForwardedFor, xEnvoyExternalAddress)

		w.Write([]byte(xForwardedFor))
	})

	http.ListenAndServe(":8080", nil)
}
