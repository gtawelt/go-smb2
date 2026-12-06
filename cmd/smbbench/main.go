// Command smbbench measures sequential write and read throughput against a
// real SMB server. Example:
//
//	smbbench -addr host:445 -user u -pass p -share data -size 2048 -block 1
package main

import (
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"runtime/pprof"
	"time"

	smb2 "github.com/cloudsoda/go-smb2"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:445", "server host:port")
	user := flag.String("user", "", "user")
	pass := flag.String("pass", "", "password")
	share := flag.String("share", "", "share name")
	sizeMB := flag.Int("size", 1024, "file size in MiB")
	blockMB := flag.Int("block", 1, "application I/O size in MiB")
	runs := flag.Int("runs", 3, "repetitions")
	cpu := flag.String("cpuprofile", "", "write cpu profile")
	flag.Parse()
	if *cpu != "" {
		pf, _ := os.Create(*cpu)
		pprof.StartCPUProfile(pf)
		defer pprof.StopCPUProfile()
	}

	d := &smb2.Dialer{Initiator: &smb2.NTLMInitiator{User: *user, Password: *pass}}
	s, err := d.Dial(context.Background(), *addr)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Logoff()
	host, _, _ := net.SplitHostPort(*addr)
	fs, err := s.Mount(*share)
	if err != nil {
		log.Fatal(err)
	}
	defer fs.Umount()

	name := fmt.Sprintf("smbbench-%d.bin", os.Getpid())
	block := make([]byte, *blockMB<<20)
	rand.Read(block)
	total := int64(*sizeMB) << 20
	mbps := func(d time.Duration) float64 { return float64(total) / (1 << 20) / d.Seconds() }

	for i := 0; i < *runs; i++ {
		f, err := fs.Create(name)
		if err != nil {
			log.Fatal(err)
		}
		t0 := time.Now()
		for off := int64(0); off < total; off += int64(len(block)) {
			if _, err := f.Write(block); err != nil {
				log.Fatal(err)
			}
		}
		f.Sync()
		f.Close()
		w := time.Since(t0)

		f, err = fs.Open(name)
		if err != nil {
			log.Fatal(err)
		}
		t0 = time.Now()
		n, err := io.CopyBuffer(struct{ io.Writer }{io.Discard}, struct{ io.Reader }{f}, block)
		f.Close()
		if err != nil || n != total {
			log.Fatalf("read %d of %d: %v", n, total, err)
		}
		r := time.Since(t0)
		fmt.Printf("%s run %d: write %.0f MiB/s, read %.0f MiB/s\n", host, i+1, mbps(w), mbps(r))
	}
	fs.Remove(name)
}
