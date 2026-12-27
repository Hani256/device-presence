package main

import (
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"net"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:9999", "backend UDP address")
	n := flag.Int("n", 10, "number of devices")
	interval := flag.Duration("interval", 2*time.Second, "heartbeat interval")
	churn := flag.Bool("churn", false, "randomly switch devices off and on")
	flag.Parse()

	for i := range *n {
		id := fmt.Sprintf("SIM-%04d", i)
		go runDevice(id, *addr, *interval, *churn)
	}
	log.Printf("simulating %d devices -> %s", *n, *addr)
	select {}
}

func runDevice(id, addr string, interval time.Duration, churn bool) {
	conn, err := net.Dial("udp", addr)
	if err != nil {
		log.Printf("%s: %v", id, err)
		return
	}
	defer conn.Close()

	// Random start delay so devices don't all send at the same moment.
	time.Sleep(rand.N(interval))

	for {
		end := time.Now().Add(10*time.Second + rand.N(50*time.Second))
		for !churn || time.Now().Before(end) {
			fmt.Fprintf(conn, "HB %s", id)
			time.Sleep(interval)
		}

		// Switch off: sometimes gracefully, sometimes like a power cut.
		if rand.N(2) == 0 {
			fmt.Fprintf(conn, "BYE %s", id)
		}
		time.Sleep(5*time.Second + rand.N(25*time.Second))
	}
}
