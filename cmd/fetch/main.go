package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Println("usage: fetch URL OUT")
		return
	}
	c := &http.Client{Timeout: 280 * time.Second}
	req, err := http.NewRequest("GET", os.Args[1], nil)
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := c.Do(req)
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	defer resp.Body.Close()
	f, err := os.Create(os.Args[2])
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	defer f.Close()
	n, err := io.Copy(f, resp.Body)
	fmt.Println("status", resp.StatusCode, "bytes", n, "err", err)
}
