// Standalone disposable-network probe. Built statically and imported into a fresh
// offline Docker engine; it has no ship identity, credentials or host access.
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func main() {
	if os.Args[1] == "http" {
		http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, "project-probe") })
		if err := http.ListenAndServe(":"+os.Args[2], nil); err != nil {
			panic(err)
		}
		return
	}
	port, _ := strconv.Atoi(os.Args[1])
	c, err := net.ListenUDP("udp4", &net.UDPAddr{Port: port})
	if err != nil {
		panic(err)
	}
	go func() {
		for {
			for _, address := range os.Args[2:] {
				a, e := net.ResolveUDPAddr("udp4", address)
				if e != nil {
					panic(e)
				}
				c.WriteToUDP([]byte(fmt.Sprintf("ping:%d", port)), a)
			}
			time.Sleep(time.Second)
		}
	}()
	buf := make([]byte, 2048)
	for {
		n, a, e := c.ReadFromUDP(buf)
		if e != nil {
			panic(e)
		}
		data := string(buf[:n])
		row, _ := json.Marshal(map[string]any{"port": port, "source": a.String(), "data": data})
		fmt.Println(string(row))
		if strings.HasPrefix(data, "ping:") {
			c.WriteToUDP([]byte("pong:"+data), a)
		}
	}
}
