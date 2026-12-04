package main

import (
	"fmt"
	"log"
	"net/http"
)

func main() {
	fmt.Println("Server Ready")
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {})
	log.Fatal(http.ListenAndServe(":8000", nil))
}
