package main

import (
	"flag"
	"log"
)

func main() {
	addr := flag.String("addr", ":8080", "http service address")
	flag.Parse()

	server := NewServer()
	log.Fatal(server.Start(*addr))
}