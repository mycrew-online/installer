package main

import (
	"net/http"
	"time"
)

// answers reports whether a page is served at u.
func answers(u string) bool {
	res, err := (&http.Client{Timeout: 2 * time.Second}).Get(u)
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}
