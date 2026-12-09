package main

import (
	"crypto/md5"
	"fmt"
)

func hashString(s string) string {
	hash := md5.Sum([]byte(s))
	return fmt.Sprintf("%x", hash)
}
